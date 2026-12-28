package mail

import (
	"fmt"
	"strings"
)

// Lang picks the mail language from an Accept-Language header: German or English.
func Lang(acceptLanguage string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(acceptLanguage)), "de") {
		return "de"
	}
	return "en"
}

const (
	footerDE = "\n\nDiese Mail kommt von einem selbst gehosteten Omerta-Server. Sie enthält nie Finanzdaten.\n"
	footerEN = "\n\nThis mail comes from a self-hosted Omerta server. It never contains financial data.\n"
)

func pick(lang, de, en string) string {
	if lang == "de" {
		return de
	}
	return en
}

func footer(lang string) string { return pick(lang, footerDE, footerEN) }

// Invite tells someone that inviter invites them. The workspace is not named: the invite
// page shows it to whoever opens the link.
func Invite(lang, inviter, link string) (subject, body string) {
	inviter = oneLine(inviter)
	return fmt.Sprintf(pick(lang, "%s lädt dich zu Omerta ein", "%s invites you to Omerta"), inviter),
		fmt.Sprintf(pick(lang,
			"%s lädt dich zu Omerta ein. Öffne den Link, um zu sehen, wozu, und um anzunehmen:\n\n%s\n\nDer Link gilt 7 Tage und nur einmal. Wenn du nichts damit anfangen kannst, ignoriere diese Mail.",
			"%s invites you to Omerta. Open the link to see what for and to accept:\n\n%s\n\nThe link works once and for 7 days. If you do not know what this is about, ignore this mail."),
			inviter, link) + footer(lang)
}

// PasswordReset carries a reset link.
func PasswordReset(lang, link string) (subject, body string) {
	return pick(lang, "Neues Passwort für Omerta", "New password for Omerta"),
		fmt.Sprintf(pick(lang,
			"Über diesen Link setzt du ein neues Passwort:\n\n%s\n\nEr gilt 24 Stunden und nur einmal. Wenn du das nicht angefordert hast, ignoriere diese Mail; dein Passwort bleibt, wie es ist.",
			"Use this link to set a new password:\n\n%s\n\nIt works once and for 24 hours. If you did not ask for it, ignore this mail; your password stays as it is."),
			link) + footer(lang)
}

// Notice kinds.
const (
	NoticeDevicePaired    = "device_paired"
	NoticePasswordChanged = "password_changed"
	NoticeRemoved         = "removed"
	NoticeSSOConnected    = "sso_connected"
)

// Notice is a security notice; detail is a device, workspace or provider name.
func Notice(lang, kind, detail string) (subject, body string) {
	detail = oneLine(detail)
	switch kind {
	case NoticeDevicePaired:
		subject = pick(lang, "Neues Gerät mit Omerta gekoppelt", "New device paired with Omerta")
		body = fmt.Sprintf(pick(lang,
			"Das Gerät „%s“ hat jetzt Zugriff auf dein Omerta-Konto. Warst du das nicht, trenne es unter Einstellungen → Geräte und ändere dein Passwort.",
			"The device \"%s\" now has access to your Omerta account. If this was not you, revoke it under Settings → Devices and change your password."), detail)
	case NoticePasswordChanged:
		subject = pick(lang, "Dein Omerta-Passwort wurde geändert", "Your Omerta password was changed")
		body = pick(lang,
			"Dein Passwort wurde geändert, andere Browser-Sitzungen sind beendet. Warst du das nicht, wende dich an den Admin deines Servers.",
			"Your password was changed and other browser sessions have ended. If this was not you, contact the admin of your server.")
	case NoticeSSOConnected:
		subject = pick(lang, "Neue Anmeldung mit Omerta verbunden", "New sign-in connected to Omerta")
		body = fmt.Sprintf(pick(lang,
			"Mit „%s“ kann man sich jetzt bei deinem Omerta-Konto anmelden. Warst du das nicht, trenne es unter Einstellungen → Konto und ändere dein Passwort.",
			"\"%s\" can now sign in to your Omerta account. If this was not you, disconnect it under Settings → Account and change your password."), detail)
	case NoticeRemoved:
		subject = pick(lang, "Du bist nicht mehr Mitglied eines Omerta-Bereichs", "You are no longer a member of an Omerta workspace")
		body = fmt.Sprintf(pick(lang,
			"Dein Zugriff auf „%s“ wurde beendet. Dein eigener Bereich bleibt unverändert.",
			"Your access to \"%s\" has ended. Your own workspace is unchanged."), detail)
	}
	return subject, body + footer(lang)
}

// Test is the admin's test mail.
func Test(lang string) (subject, body string) {
	return pick(lang, "Testmail von Omerta", "Test mail from Omerta"),
		pick(lang, "Der Mailversand funktioniert.", "Sending mail works.") + footer(lang)
}
