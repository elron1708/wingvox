package companion

// nimmVorrang laesst die anderen am gemeinsamen lokalen Modell warten, solange der
// Spieler auf diesen Begleiter wartet.
func (c *Controller) nimmVorrang() {
	for _, m := range []any{c.model, c.funk.modell} {
		if v, ok := m.(interface{ SpielerSpricht() func() }); ok {
			c.vorrang = append(c.vorrang, v.SpielerSpricht())
		}
	}
}

func (c *Controller) gibVorrangZurueck() {
	for _, f := range c.vorrang {
		f()
	}
	c.vorrang = nil
}
