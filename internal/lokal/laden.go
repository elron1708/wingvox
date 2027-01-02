package lokal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Ein Download darf beliebig lange dauern, solange Daten kommen. Reisst er ab,
// geht es an derselben Stelle weiter.
var (
	ladeStille   = time.Minute // so lange darf nichts kommen
	ladePause    = 3 * time.Second
	ladeVersuche = 5 // hintereinander ohne ein neues Byte
)

var errStille = errors.New("es kamen keine Daten mehr")

type httpStatus int

func (h httpStatus) Error() string { return fmt.Sprintf("HTTP %d", int(h)) }

// ladeDatei schreibt die Datei unter url nach ziel und meldet den Fortschritt.
// gesamt ist -1, wenn der Server die Groesse nicht nennt.
func ladeDatei(ctx context.Context, url string, ziel *os.File, melde func(geladen, gesamt int64)) (int64, error) {
	return ladeAb(ctx, url, ziel, 0, "", melde)
}

// ungeprueft setzt einen Download ohne If-Range fort. Nur fuer Dateien, deren
// Pruefsumme danach verglichen wird.
const ungeprueft = "*"

// ladeAb macht dort weiter, wo ein frueherer Download stehen blieb.
func ladeAb(ctx context.Context, url string, ziel *os.File, geladen int64, kennung string, melde func(geladen, gesamt int64)) (int64, error) {
	gesamt := int64(-1)
	for leer := 0; ; {
		vorher := geladen
		err := ladeStueck(ctx, url, ziel, &geladen, &gesamt, &kennung, melde)
		if err == nil {
			return geladen, nil
		}
		if ctx.Err() != nil {
			return geladen, ctx.Err()
		}
		var h httpStatus
		if errors.As(err, &h) && h >= 400 && h < 500 && h != http.StatusTooManyRequests && h != http.StatusRequestTimeout {
			return geladen, err
		}
		if leer++; geladen > vorher {
			leer = 0
		}
		if leer >= ladeVersuche {
			return geladen, err
		}
		select {
		case <-ctx.Done():
			return geladen, ctx.Err()
		case <-time.After(ladePause):
		}
	}
}

func ladeStueck(ctx context.Context, url string, ziel *os.File, geladen, gesamt *int64, kennung *string, melde func(int64, int64)) error {
	ctx, abbruch := context.WithCancelCause(ctx)
	defer abbruch(nil)
	wache := time.AfterFunc(ladeStille, func() { abbruch(errStille) })
	defer wache.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if *geladen > 0 && *kennung != "" {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", *geladen))
		if *kennung != ungeprueft {
			req.Header.Set("If-Range", *kennung)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ursache(ctx, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusPartialContent && strings.HasPrefix(resp.Header.Get("Content-Range"), "bytes "+strconv.FormatInt(*geladen, 10)+"-"):
		if *gesamt < 0 && resp.ContentLength > 0 {
			*gesamt = *geladen + resp.ContentLength
		}
	case resp.StatusCode == http.StatusOK:
		// Der Server faengt von vorn an, also auch die Datei.
		*geladen, *gesamt, *kennung = 0, resp.ContentLength, resp.Header.Get("ETag")
		if strings.HasPrefix(*kennung, "W/") {
			*kennung = ""
		}
		if err := ziel.Truncate(0); err != nil {
			return err
		}
	default:
		return httpStatus(resp.StatusCode)
	}
	if _, err := ziel.Seek(*geladen, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, 64*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			wache.Reset(ladeStille)
			if _, err := ziel.Write(buf[:n]); err != nil {
				return err
			}
			*geladen += int64(n)
			melde(*geladen, *gesamt)
		}
		if errors.Is(rerr, io.EOF) {
			if *gesamt >= 0 && *geladen != *gesamt {
				return io.ErrUnexpectedEOF
			}
			return nil
		}
		if rerr != nil {
			return ursache(ctx, rerr)
		}
	}
}

// ursache nennt die Stille beim Namen, statt nur „context canceled“.
func ursache(ctx context.Context, err error) error {
	if errors.Is(context.Cause(ctx), errStille) {
		return errStille
	}
	return err
}
