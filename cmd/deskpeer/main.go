package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	updaternative "github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/unattended"
)

const defaultServerURL = "https://signal.syngnat.top:8443"

type app struct {
	client   *client.Client
	identity *identity.Identity

	user     client.User
	devices  []client.Device
	selected string

	unattendedConnect      bool
	unattendedPassword     string
	showUnattendedPassword bool
	sessionAuthErr         string

	settingsOpen           bool
	settingsPassword       string
	showSettingsPassword   bool
	settingsErr            string
	settingsStatus         string
	localUnattendedEnabled bool

	email        string
	password     string
	showPassword bool
	busy         bool
	err          string
	status       string

	win        *mygo.Window
	session    *controllerSession
	sessionWin *mygo.Window
}

func main() {
	mygo.Use(updaternative.Plugin)

	baseURL := strings.TrimSpace(os.Getenv("DESKPEER_URL"))
	if baseURL == "" {
		baseURL = defaultServerURL
	}

	app := &app{
		client: client.New(baseURL),
		status: "Not signed in",
	}
	if id, err := loadIdentity(); err == nil {
		app.identity = id
	} else {
		log.Printf("load identity: %v", err)
	}

	app.loadLocalUnattended()

	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "DeskPeer",
			Width:     980,
			Height:    660,
			MinWidth:  760,
			MinHeight: 520,
			Content:   ui.View(app.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *app) view(c *ui.Context) {
	if a.user.ID == "" {
		a.loginView(c)
	} else {
		a.devicesView(c)
	}
	a.settingsModal(c)
}

func (a *app) loginView(c *ui.Context) {
	ui.Column(c).Fill().Center().Padding(32).Children(func() {
		ui.Column(c).Width(420).Gap(16).Children(func() {
			ui.Text(c, "DeskPeer").FontSize(34).Bold()
			ui.Text(c, "Sign in to your self-hosted remote desktop").FontSize(14)
			ui.Text(c, "Server: "+a.clientAccessHost()).FontSize(13)
			ui.Text(c, "Version "+currentVersion()).FontSize(12)

			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "Email").FontSize(13)
				email := ui.TextInput(c, &a.email).
					Label("Email").
					Placeholder("you@example.com").
					AutoFocus()
				if email.Submitted() {
					a.signIn()
				}
			})

			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "Password").FontSize(13)
				ui.Row(c).Gap(8).Children(func() {
					password := ui.TextInput(c, &a.password).
						Label("Password").
						Placeholder("Password")
					if !a.showPassword {
						password.Password()
					}
					if password.Submitted() {
						a.signIn()
					}
					label := "Show"
					if a.showPassword {
						label = "Hide"
					}
					ui.Button(c, label).Label(label + " password").OnClick(func() {
						a.showPassword = !a.showPassword
					})
				})
			})

			if a.err != "" {
				ui.Text(c, "Error: "+a.err).FontSize(14)
			}
			if a.busy {
				ui.Text(c, "Signing in…").FontSize(14)
			}
			ui.PrimaryButton(c, "Sign in").Disabled(a.busy).OnClick(a.signIn)
			ui.Button(c, "Check for updates").Label("Check for updates").OnClick(updater.CheckForUpdates)
			ui.Text(c, "Accounts are created on the DeskPeer server with deskpeer-server admin create-user.").FontSize(13)
		})
	})
}

func (a *app) devicesView(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(18).Gap(12).Children(func() {
			ui.Text(c, "DeskPeer").FontSize(20).Bold()
			ui.Text(c, currentVersion()).FontSize(12)
			ui.Box(c).Grow(1)
			ui.Text(c, a.user.Email).FontSize(13)
			ui.Button(c, "Updates").Label("Check for updates").OnClick(updater.CheckForUpdates)
			ui.Button(c, "Refresh").OnClick(a.refreshDevices)
			ui.Button(c, "Security").OnClick(func() { a.settingsOpen = true })
			ui.Button(c, "Sign out").OnClick(a.signOut)
		})

		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(300).Padding(16).Gap(8).Children(func() {
				ui.Text(c, "Devices").FontSize(16).Bold()
				if len(a.devices) == 0 {
					ui.Text(c, "No devices yet.").FontSize(13)
				}
				for _, device := range a.devices {
					label := "  " + device.Name
					if device.ID == a.selected {
						label = "› " + device.Name
					}
					c.Key("device-" + device.ID)
					ui.Button(c, label).OnClick(func() {
						a.selected = device.ID
					})
					ui.Text(c, "    "+device.Platform+" · "+shortID(device.ID)).FontSize(12)
				}
				ui.Box(c).Grow(1)
				ui.Button(c, "Register this PC").Disabled(a.busy).OnClick(a.registerLocalDevice)
			})

			ui.Column(c).Grow(1).Padding(24).Gap(12).Children(func() {
				device, ok := a.selectedDevice()
				if !ok {
					ui.Text(c, "Select a device").FontSize(24).Bold()
					ui.Text(c, "Devices registered to this account appear in the left column.").FontSize(14)
					return
				}
				ui.Text(c, device.Name).FontSize(28).Bold()
				ui.Text(c, device.Platform).FontSize(14)
				ui.Text(c, "Device ID: "+device.ID).FontSize(12)
				ui.Text(c, "Created: "+device.CreatedAt).FontSize(12)
				if device.LastSeenAt != "" {
					ui.Text(c, "Last seen: "+device.LastSeenAt).FontSize(12)
				}
				ui.Box(c).Grow(1)
				ui.Text(c, "Transport: P2P first; TURN relay only when direct ICE fails.").FontSize(13)
				connectionToggle := ui.Checkbox(c, &a.unattendedConnect, "Use unattended password")
				if connectionToggle.Changed() && !a.unattendedConnect {
					a.unattendedPassword = ""
					a.sessionAuthErr = ""
				}
				if a.unattendedConnect {
					field := ui.Field(c, "Unattended password", func() {
						ui.Row(c).Gap(8).Children(func() {
							input := ui.TextInput(c, &a.unattendedPassword)
							if !a.showUnattendedPassword {
								input.Password()
							}
							if input.Changed() && a.sessionAuthErr != "" {
								a.sessionAuthErr = ""
								a.err = ""
							}
							label := "Show"
							if a.showUnattendedPassword {
								label = "Hide"
							}
							ui.Toggle(c, &a.showUnattendedPassword, label).Label("Show unattended password")
						})
					})
					field.Description("At least 10 characters. The password is encrypted to this device's key.").Error(a.sessionAuthErr)
				}
				if a.session == nil {
					label := "Connect"
					if a.unattendedConnect {
						label = "Connect unattended"
					}
					ui.PrimaryButton(c, label).Disabled(a.busy).OnClick(a.startSession)
				} else {
					ui.Text(c, "Session window open").FontSize(13)
				}
				if a.err != "" {
					ui.Text(c, "Error: "+a.err).FontSize(13)
				}
				if a.status != "" {
					ui.Text(c, a.status).FontSize(13)
				}
			})
		})
	})
}

func (a *app) signIn() {
	if a.busy {
		return
	}
	email := strings.TrimSpace(a.email)
	if email == "" {
		a.err = "Enter your email address."
		return
	}
	if a.password == "" {
		a.err = "Enter your password."
		return
	}

	a.busy = true
	a.err = ""
	a.status = "Signing in…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		user, err := a.client.Login(ctx, email, a.password)
		if err != nil {
			a.update(func() {
				a.busy = false
				a.err = readableError(err)
				a.status = "Not signed in"
			})
			return
		}
		devices, err := a.client.ListDevices(ctx)
		a.update(func() {
			a.busy = false
			a.user = user
			a.password = ""
			a.devices = devices
			a.selected = firstDeviceID(devices)
			if err != nil {
				a.err = readableError(err)
				a.status = "Signed in; could not load devices"
			} else {
				a.err = ""
				a.status = fmt.Sprintf("Signed in as %s", user.Email)
			}
		})
	}()
}

func (a *app) refreshDevices() {
	if a.busy || a.user.ID == "" {
		return
	}
	a.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		devices, err := a.client.ListDevices(ctx)
		a.update(func() {
			a.busy = false
			if err != nil {
				a.err = readableError(err)
				return
			}
			a.devices = devices
			if _, ok := a.selectedDevice(); !ok {
				a.selected = firstDeviceID(devices)
			}
			a.err = ""
		})
	}()
}

func (a *app) registerLocalDevice() {
	if a.busy || a.user.ID == "" {
		return
	}
	a.busy = true
	a.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if a.identity == nil {
			id, err := identity.LoadOrCreate(identityPath())
			if err != nil {
				a.update(func() { a.busy = false; a.err = readableError(err) })
				return
			}
			a.identity = id
		}
		publicKey, err := a.identity.PublicBundle()
		if err != nil {
			a.update(func() { a.busy = false; a.err = readableError(err) })
			return
		}
		hostname, _ := os.Hostname()
		if hostname == "" {
			hostname = "This PC"
		}
		device, err := a.client.CreateDevice(ctx, hostname, runtime.GOOS, publicKey)
		if err != nil {
			a.update(func() { a.busy = false; a.err = readableError(err) })
			return
		}
		a.identity.DeviceID = device.ID
		if err := a.identity.Save(identityPath()); err != nil {
			log.Printf("save identity: %v", err)
		}
		devices, _ := a.client.ListDevices(ctx)
		a.update(func() {
			a.busy = false
			a.devices = devices
			a.selected = device.ID
			a.status = "Registered " + device.Name
		})
	}()
}

func (a *app) signOut() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.client.Logout(ctx)
	}()
	a.user = client.User{}
	a.devices = nil
	a.selected = ""
	a.password = ""
	a.showPassword = false
	a.unattendedConnect = false
	a.unattendedPassword = ""
	a.showUnattendedPassword = false
	a.sessionAuthErr = ""
	a.settingsPassword = ""
	a.settingsErr = ""
	a.err = ""
	a.status = "Not signed in"
}

func (a *app) selectedDevice() (client.Device, bool) {
	for _, device := range a.devices {
		if device.ID == a.selected {
			return device, true
		}
	}
	return client.Device{}, false
}

func (a *app) clientAccessHost() string {
	u := a.client.BaseURL()
	return strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
}

func (a *app) update(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

func firstDeviceID(devices []client.Device) string {
	if len(devices) == 0 {
		return ""
	}
	return devices[0].ID
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func currentVersion() string {
	version := strings.TrimSpace(mygo.App.Version())
	if version == "" {
		return "dev"
	}
	return version
}
func readableError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (a *app) loadLocalUnattended() {
	state, err := unattended.Load(unattendedStatePath())
	if err != nil {
		a.settingsErr = readableError(err)
		a.settingsStatus = "Could not read the local unattended setting."
		return
	}
	a.localUnattendedEnabled = state.Enabled
	if state.Enabled {
		a.settingsStatus = "Unattended access is on for this PC's Agent."
	} else {
		a.settingsStatus = "Unattended access is off for this PC's Agent."
	}
}

func (a *app) saveUnattendedPassword() {
	if a.busy {
		return
	}
	password := a.settingsPassword
	a.settingsErr = ""
	if password == "" {
		a.settingsErr = "Enter a password before enabling unattended access."
		return
	}
	if len(password) < unattended.MinPasswordLength {
		a.settingsErr = fmt.Sprintf("Use at least %d characters.", unattended.MinPasswordLength)
		return
	}
	a.busy = true
	go func() {
		err := unattended.SetPassword(unattendedStatePath(), password)
		a.update(func() {
			a.busy = false
			if err != nil {
				a.settingsErr = readableError(err)
				a.settingsStatus = "Could not enable unattended access."
				return
			}
			a.localUnattendedEnabled = true
			a.settingsPassword = ""
			a.settingsErr = ""
			a.settingsStatus = "Unattended access is on. This PC's Agent will require the password."
			a.status = "Unattended access enabled"
		})
	}()
}

func (a *app) disableUnattended() {
	if a.busy {
		return
	}
	a.busy = true
	a.settingsErr = ""
	go func() {
		err := unattended.Disable(unattendedStatePath())
		a.update(func() {
			a.busy = false
			if err != nil {
				a.settingsErr = readableError(err)
				a.settingsStatus = "Could not disable unattended access."
				return
			}
			a.localUnattendedEnabled = false
			a.settingsPassword = ""
			a.settingsStatus = "Unattended access is off. The Agent will reject unattended requests."
			a.status = "Unattended access disabled"
		})
	}()
}

func (a *app) settingsModal(c *ui.Context) {
	if !a.settingsOpen {
		return
	}
	modal := ui.Modal(c, &a.settingsOpen, func() {
		ui.Column(c).Width(480).Padding(24).Gap(14).Children(func() {
			ui.Text(c, "Unattended access").FontSize(22).Bold()
			ui.Text(c, a.settingsStatus).FontSize(13)
			ui.Text(c, "The password is stored only on this PC as an Argon2id hash. A controller encrypts it to this device's X25519 key.").FontSize(13)
			field := ui.Field(c, "New unattended password", func() {
				ui.Row(c).Gap(8).Children(func() {
					input := ui.TextInput(c, &a.settingsPassword)
					if !a.showSettingsPassword {
						input.Password()
					}
					if input.Changed() && a.settingsErr != "" {
						a.settingsErr = ""
					}
					label := "Show"
					if a.showSettingsPassword {
						label = "Hide"
					}
					ui.Toggle(c, &a.showSettingsPassword, label).Label("Show unattended password")
				})
			})
			field.Description(fmt.Sprintf("At least %d characters.", unattended.MinPasswordLength)).Error(a.settingsErr)
			ui.Row(c).Gap(8).Children(func() {
				ui.PrimaryButton(c, "Enable unattended access").Disabled(a.busy).OnClick(a.saveUnattendedPassword)
				ui.Button(c, "Disable").Disabled(a.busy || !a.localUnattendedEnabled).OnClick(a.disableUnattended)
				ui.Button(c, "Close").OnClick(func() {
					a.settingsOpen = false
					a.settingsPassword = ""
					a.settingsErr = ""
				})
			})
		})
	})
	if modal.Dismissed() {
		a.settingsPassword = ""
		a.settingsErr = ""
	}
}

func unattendedStatePath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_UNATTENDED_PATH")); path != "" {
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "unattended.json")
}

func loadIdentity() (*identity.Identity, error) {
	return identity.LoadOrCreate(identityPath())
}
func identityPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "identity.json")
}
