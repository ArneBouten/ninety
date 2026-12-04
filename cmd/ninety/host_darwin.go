package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func attachConsole() {}

func dataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "Ninety")
}

const caseInsensitiveFS = true // the default APFS volume ignores case

func installedExe() string { return filepath.Join(dataDir(), "ninety") }

func servicesDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Services")
}

// applescript quotes a Go string for AppleScript.
func applescript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func osa(script string) (string, error) {
	out, err := exec.Command("/usr/bin/osascript", "-e", script).Output()
	return strings.TrimSpace(string(out)), err
}

func alert(title, msg string) {
	if _, err := osa(fmt.Sprintf(`display dialog %s with title %s buttons {"OK"} default button "OK"`, applescript(msg), applescript(title))); err != nil {
		fmt.Println(msg)
	}
}

func confirm(title, msg, okLabel string) bool {
	out, err := osa(fmt.Sprintf(`display dialog %s with title %s buttons {"Cancel", %s} default button "Cancel" cancel button "Cancel" with icon caution`,
		applescript(msg), applescript(title), applescript(okLabel)))
	return err == nil && strings.Contains(out, okLabel)
}

func notify(msg string) {
	osa(fmt.Sprintf(`display notification %s with title %s`, applescript(msg), applescript(appName)))
}

func findMplus() string {
	if p := os.Getenv("NINETY_MPLUS"); p != "" {
		return p
	}
	if p := firstExisting("/Applications/Mplus/mplus", "/Applications/Mplus*/mplus", "/Applications/MplusDemo/mpdemo", "/Applications/Mplus Demo/mpdemo"); p != "" {
		return p
	}
	return findOnPath("mplus", "mpdemo")
}

func runMplus(exe, inp, out string) error {
	notify("Mplus is running " + filepath.Base(inp))
	cmd := exec.Command(exe, inp, out)
	cmd.Dir = filepath.Dir(inp)
	return cmd.Run()
}

func openFile(path string) {
	if exec.Command("/usr/bin/open", path).Run() != nil {
		exec.Command("/usr/bin/open", "-t", path).Run()
	}
}

func self() string {
	p, _ := os.Executable()
	p, _ = filepath.EvalSymlinks(p)
	return p
}

func defaultAction() {
	if self() == installedExe() {
		alert(appName, "Ninety is installed.\n\nRight-click an .inp file in Finder and choose Quick Actions.")
		return
	}
	install(true)
}

type quickAction struct{ name, verb string }

// Quick Actions have no submenu of their own, so each name starts with Ninety.
var quickActions = func() []quickAction {
	var out []quickAction
	for _, a := range actions {
		out = append(out, quickAction{"Ninety: " + a.label, a.verb})
	}
	return out
}()

func install(fromDoubleClick bool) {
	exe := installedExe()
	if err := os.MkdirAll(dataDir(), 0o755); err != nil {
		alert(appName, "Ninety could not be installed: "+err.Error())
		return
	}
	if self() != exe {
		data, err := os.ReadFile(self())
		if err == nil {
			tmp := exe + ".new"
			if err = os.WriteFile(tmp, data, 0o755); err == nil {
				err = os.Rename(tmp, exe)
			}
		}
		if err != nil {
			alert(appName, "Ninety could not be installed: "+err.Error())
			return
		}
	}
	exec.Command("/usr/bin/xattr", "-d", "com.apple.quarantine", exe).Run()
	for _, qa := range quickActions {
		if err := writeWorkflow(qa, exe); err != nil {
			alert(appName, "Ninety could not be installed: "+err.Error())
			return
		}
	}
	exec.Command("/System/Library/CoreServices/pbs", "-update").Run()
	msg := "Ninety is installed.\n\nRight-click an .inp file in Finder and choose Quick Actions.\n\nTo remove Ninety, run: ~/Library/Application\\ Support/Ninety/ninety uninstall"
	fmt.Println(msg)
	if fromDoubleClick {
		alert(appName, msg)
	}
}

func uninstall() {
	for _, qa := range quickActions {
		os.RemoveAll(filepath.Join(servicesDir(), qa.name+".workflow"))
	}
	exec.Command("/System/Library/CoreServices/pbs", "-update").Run()
	os.Remove(installedExe())
	fmt.Println("Ninety is removed.")
	if !quiet {
		alert(appName, "Ninety is removed.")
	}
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func writeWorkflow(qa quickAction, exe string) error {
	dir := filepath.Join(servicesDir(), qa.name+".workflow", "Contents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	script := fmt.Sprintf("for f in \"$@\"; do\n  '%s' %s \"$f\"\ndone", strings.ReplaceAll(exe, "'", `'\''`), qa.verb)
	info := fmt.Sprintf(infoPlist, xmlEscape(qa.name))
	doc := fmt.Sprintf(documentWflow, xmlEscape(script))
	if err := os.WriteFile(filepath.Join(dir, "Info.plist"), []byte(info), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "document.wflow"), []byte(doc), 0o644)
}

const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>NSServices</key>
	<array>
		<dict>
			<key>NSMenuItem</key>
			<dict>
				<key>default</key>
				<string>%s</string>
			</dict>
			<key>NSMessage</key>
			<string>runWorkflowAsService</string>
			<key>NSRequiredContext</key>
			<dict>
				<key>NSApplicationIdentifier</key>
				<string>com.apple.finder</string>
			</dict>
			<key>NSSendFileTypes</key>
			<array>
				<string>public.item</string>
			</array>
		</dict>
	</array>
</dict>
</plist>
`

const documentWflow = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AMApplicationBuild</key>
	<string>528</string>
	<key>AMApplicationVersion</key>
	<string>2.10</string>
	<key>AMDocumentVersion</key>
	<string>2</string>
	<key>actions</key>
	<array>
		<dict>
			<key>action</key>
			<dict>
				<key>AMAccepts</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Optional</key>
					<true/>
					<key>Types</key>
					<array>
						<string>com.apple.cocoa.string</string>
					</array>
				</dict>
				<key>AMActionVersion</key>
				<string>2.0.3</string>
				<key>AMApplication</key>
				<array>
					<string>Automator</string>
				</array>
				<key>AMParameterProperties</key>
				<dict>
					<key>COMMAND_STRING</key>
					<dict/>
					<key>CheckedForUserDefaultShell</key>
					<dict/>
					<key>inputMethod</key>
					<dict/>
					<key>shell</key>
					<dict/>
					<key>source</key>
					<dict/>
				</dict>
				<key>AMProvides</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Types</key>
					<array>
						<string>com.apple.cocoa.string</string>
					</array>
				</dict>
				<key>ActionBundlePath</key>
				<string>/System/Library/Automator/Run Shell Script.action</string>
				<key>ActionName</key>
				<string>Run Shell Script</string>
				<key>ActionParameters</key>
				<dict>
					<key>COMMAND_STRING</key>
					<string>%s</string>
					<key>CheckedForUserDefaultShell</key>
					<true/>
					<key>inputMethod</key>
					<integer>1</integer>
					<key>shell</key>
					<string>/bin/zsh</string>
					<key>source</key>
					<string></string>
				</dict>
				<key>BundleIdentifier</key>
				<string>com.apple.RunShellScript</string>
				<key>CFBundleVersion</key>
				<string>2.0.3</string>
				<key>CanShowSelectedItemsWhenRun</key>
				<false/>
				<key>CanShowWhenRun</key>
				<true/>
				<key>Category</key>
				<array>
					<string>AMCategoryUtilities</string>
				</array>
				<key>Class Name</key>
				<string>RunShellScriptAction</string>
				<key>InputUUID</key>
				<string>6B3A3E3F-6F0A-4B8E-9C2D-1A2B3C4D5E01</string>
				<key>Keywords</key>
				<array>
					<string>Shell</string>
					<string>Script</string>
				</array>
				<key>OutputUUID</key>
				<string>6B3A3E3F-6F0A-4B8E-9C2D-1A2B3C4D5E02</string>
				<key>UUID</key>
				<string>6B3A3E3F-6F0A-4B8E-9C2D-1A2B3C4D5E03</string>
				<key>UnlocalizedApplications</key>
				<array>
					<string>Automator</string>
				</array>
				<key>arguments</key>
				<dict>
					<key>0</key>
					<dict>
						<key>default value</key>
						<integer>0</integer>
						<key>name</key>
						<string>inputMethod</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>0</string>
					</dict>
					<key>1</key>
					<dict>
						<key>default value</key>
						<string></string>
						<key>name</key>
						<string>source</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>1</string>
					</dict>
					<key>2</key>
					<dict>
						<key>default value</key>
						<false/>
						<key>name</key>
						<string>CheckedForUserDefaultShell</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>2</string>
					</dict>
					<key>3</key>
					<dict>
						<key>default value</key>
						<string></string>
						<key>name</key>
						<string>COMMAND_STRING</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>3</string>
					</dict>
					<key>4</key>
					<dict>
						<key>default value</key>
						<string>/bin/zsh</string>
						<key>name</key>
						<string>shell</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>4</string>
					</dict>
				</dict>
				<key>isViewVisible</key>
				<true/>
				<key>location</key>
				<string>450.000000:300.000000</string>
				<key>nibPath</key>
				<string>/System/Library/Automator/Run Shell Script.action/Contents/Resources/Base.lproj/main.nib</string>
			</dict>
			<key>isViewVisible</key>
			<true/>
		</dict>
	</array>
	<key>connectors</key>
	<dict/>
	<key>workflowMetaData</key>
	<dict>
		<key>serviceApplicationBundleID</key>
		<string>com.apple.finder</string>
		<key>serviceApplicationPath</key>
		<string>/System/Library/CoreServices/Finder.app</string>
		<key>serviceInputTypeIdentifier</key>
		<string>com.apple.Automator.fileSystemObject</string>
		<key>serviceOutputTypeIdentifier</key>
		<string>com.apple.Automator.nothing</string>
		<key>serviceProcessesInput</key>
		<integer>0</integer>
		<key>workflowTypeIdentifier</key>
		<string>com.apple.Automator.servicesMenu</string>
	</dict>
</dict>
</plist>
`
