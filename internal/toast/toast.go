// Package toast shows a Windows 10/11 notification under the app's own name and icon, with a
// button that opens a folder. Windows names a notification after the "AppUserModelID" that
// sends it; sent from PowerShell without one, it said "Windows PowerShell". The ID is
// registered once per user under HKCU\Software\Classes\AppUserModelId (no admin rights), with
// the app's display name and icon. Elsewhere, and if the toast fails, the caller falls back.
package toast

import (
	"encoding/base64"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"unicode/utf16"
)

// App names the sender.
type App struct {
	ID   string // e.g. "AdamUsesAI.AgentMask"
	Name string // shown on the notification
	Icon []byte // PNG, written next to the app's settings
	Dir  string // the app's per-user folder (for the icon file)
}

// Notice is one notification.
type Notice struct {
	Title, Text string
	Folder      string // "Open folder" button; "" none
	Button      string // its label, default "Open folder"
}

// script registers the ID (idempotent) and shows the toast; values come in environment
// variables so nothing is quoted into the code.
const script = `$ErrorActionPreference = 'Stop'
$k = 'HKCU:\Software\Classes\AppUserModelId\' + $env:T_ID
if (-not (Test-Path $k)) { New-Item -Path $k -Force | Out-Null }
Set-ItemProperty -Path $k -Name DisplayName -Value $env:T_NAME
if ($env:T_ICON) { Set-ItemProperty -Path $k -Name IconUri -Value $env:T_ICON }
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$e = { param($s) [Security.SecurityElement]::Escape($s) }
$act = ''
if ($env:T_FOLDER) { $u = ([Uri]$env:T_FOLDER).AbsoluteUri; $act = '<actions><action content="' + (& $e $env:T_BUTTON) + '" activationType="protocol" arguments="' + (& $e $u) + '"/></actions>' }
$launch = ''
if ($env:T_FOLDER) { $launch = ' activationType="protocol" launch="' + (& $e ([Uri]$env:T_FOLDER).AbsoluteUri) + '"' }
$x = '<toast' + $launch + '><visual><binding template="ToastGeneric"><text>' + (& $e $env:T_TITLE) + '</text><text>' + (& $e $env:T_TEXT) + '</text></binding></visual>' + $act + '</toast>'
$d = New-Object Windows.Data.Xml.Dom.XmlDocument
$d.LoadXml($x)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($env:T_ID).Show((New-Object Windows.UI.Notifications.ToastNotification $d))
`

// Show sends the notification and waits for PowerShell (a second or two). It returns an
// error off Windows or when the toast could not be shown, so the caller can fall back.
func Show(a App, n Notice) error {
	if runtime.GOOS != "windows" {
		return errNotWindows
	}
	icon := ""
	if len(a.Icon) > 0 && a.Dir != "" {
		p := filepath.Join(a.Dir, "notify-icon.png")
		if b, err := os.ReadFile(p); err != nil || string(b) != string(a.Icon) {
			_ = os.MkdirAll(a.Dir, 0o755)
			_ = os.WriteFile(p, a.Icon, 0o644)
		}
		icon = p
	}
	if n.Button == "" {
		n.Button = "Open folder"
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", Encode(script))
	cmd.Env = append(os.Environ(), "T_ID="+a.ID, "T_NAME="+a.Name, "T_ICON="+icon, "T_TITLE="+n.Title, "T_TEXT="+n.Text, "T_FOLDER="+n.Folder, "T_BUTTON="+n.Button)
	return cmd.Run()
}

// Encode: PowerShell's -EncodedCommand form (UTF-16LE, base64).
func Encode(s string) string {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2*len(u))
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[2*i:], v)
	}
	return base64.StdEncoding.EncodeToString(b)
}

type notWindows struct{}

func (notWindows) Error() string { return "toast: Windows only" }

var errNotWindows error = notWindows{}

func isWindows() bool { return runtime.GOOS == "windows" }
