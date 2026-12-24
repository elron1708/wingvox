package main

import "galaxyspar/internal/texte"

// anleitungText bleibt als deutscher Standard fuer bestehende Tests erhalten;
// die Oberflaeche holt sich das Handbuch sprachabhaengig aus internal/texte.
var anleitungText = texte.Anleitung("de")
