package texte

// Untertitel ist die Info-Zeile unter dem Programmnamen.
func Untertitel(sprache string) string {
	if Normalisiere(sprache) == "en" {
		return "AI companion for Galaxy Unwritten (unofficial)"
	}
	return "KI-Begleiter für Galaxy Unwritten (inoffiziell)"
}

// VerantwortungsSaetze liefert die fuenf wortgleichen rechtlichen Hinweise.
func VerantwortungsSaetze(sprache string) []string {
	if Normalisiere(sprache) == "en" {
		return []string{
			"This program is an unofficial, free hobby project. It is not connected to the developer of Galaxy Unwritten or to the named AI providers and is neither supported nor recommended by them.",
			"You use the program at your own risk and use only your own API key and your own account with the respective provider.",
			"The terms of use of the game and of the AI provider you choose apply. Please read them before use and comply with them.",
			"All costs and any consumption of credit or requests arise on your own account and are borne by you. The author receives nothing from this and does not refund anything.",
			"The program is provided without any warranty (see GNU GPLv3 license). The author is not liable for your actions with the program; legally mandatory liability, for example in cases of intent, remains unaffected.",
		}
	}
	return []string{
		"Dieses Programm ist ein inoffizielles, kostenloses Hobby-Projekt. Es steht in keiner Verbindung zum Entwickler von Galaxy Unwritten oder zu den genannten KI-Anbietern und wird von diesen weder unterstuetzt noch empfohlen.",
		"Du nutzt das Programm auf eigene Verantwortung und verwendest ausschliesslich deinen eigenen API-Schluessel und dein eigenes Konto beim jeweiligen Anbieter.",
		"Es gelten die Nutzungsbedingungen des Spiels und des von dir gewaehlten KI-Anbieters. Bitte lies sie vor der Nutzung und halte sie ein.",
		"Alle Kosten und jeder Verbrauch von Guthaben oder Anfragen entstehen auf deinem eigenen Konto und gehen zu deinen Lasten. Der Autor erhaelt davon nichts und erstattet nichts.",
		"Das Programm wird ohne jede Gewaehrleistung bereitgestellt (siehe GNU-GPLv3-Lizenz). Der Autor haftet nicht fuer dein Handeln mit dem Programm; gesetzlich zwingende Haftung, zum Beispiel bei Vorsatz, bleibt unberuehrt.",
	}
}
