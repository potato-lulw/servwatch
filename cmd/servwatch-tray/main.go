// servwatch-tray shows the state of your servers as an icon in the top bar,
// and in a window with the details.
package main

import (
	"log"
	"os"
	"os/exec"

	"fyne.io/systray"

	"servwatch/internal/dashboard"
	"servwatch/internal/desktop"
)

// Menu lines can't be added later without rebuilding the menu, so there is a
// fixed number of them and the unused ones are hidden.
const serverLines = 20

func main() {
	systray.Run(start, func() {})
}

func start() {
	showColor(desktop.Gray)
	systray.SetTooltip("servwatch")

	monitor, window, err := startMonitor()
	if err != nil {
		showError(err)
		return
	}

	openWindow := systray.AddMenuItem("Open dashboard", "")
	systray.AddSeparator()

	var lines []*systray.MenuItem
	for range serverLines {
		line := systray.AddMenuItem("", "")
		line.Hide()
		lines = append(lines, line)
		go openOnClick(line, window)
	}

	systray.AddSeparator()
	checkNow := systray.AddMenuItem("Check now", "")
	quit := systray.AddMenuItem("Quit", "")

	// An empty icon on the other lines makes all the text start at the same place.
	for _, item := range []*systray.MenuItem{openWindow, checkNow, quit} {
		setIcon(item, desktop.NoColor)
	}

	go openOnClick(openWindow, window)
	go func() {
		for range checkNow.ClickedCh {
			monitor.CheckNow()
		}
	}()
	go quitOnClick(quit)

	go monitor.Watch(notify, func() {
		showStatuses(lines, monitor.Statuses())
	})
}

func startMonitor() (*desktop.Monitor, *dashboard.Dashboard, error) {
	settingsPath, err := desktop.SettingsPath()
	if err != nil {
		return nil, nil, err
	}

	monitor, err := desktop.NewMonitor(settingsPath)
	if err != nil {
		return nil, nil, err
	}

	window, err := dashboard.Start(monitor)
	return monitor, window, err
}

// showError keeps the icon in the top bar, so the problem is not silent.
func showError(err error) {
	log.Println(err)
	showColor(desktop.Red)
	systray.AddMenuItem(err.Error(), "").Disable()
	go quitOnClick(systray.AddMenuItem("Quit", ""))
}

func openOnClick(item *systray.MenuItem, window *dashboard.Dashboard) {
	for range item.ClickedCh {
		if err := window.Open(""); err != nil {
			log.Println("could not open the dashboard:", err)
		}
	}
}

func quitOnClick(item *systray.MenuItem) {
	<-item.ClickedCh
	systray.Quit()
	os.Exit(0)
}

func showStatuses(lines []*systray.MenuItem, statuses []desktop.Status) {
	for index, line := range lines {
		if index < len(statuses) {
			status := statuses[index]
			line.SetTitle(status.Server.Name + ": " + status.Short())
			setIcon(line, status.Color())
			line.Show()
		} else {
			line.Hide()
		}
	}
	showColor(desktop.WorstColor(statuses))
}

func showColor(shade desktop.Color) {
	icon, err := desktop.Icon(shade)
	if err != nil {
		log.Println("could not draw the icon:", err)
		return
	}
	systray.SetIcon(icon)
}

func setIcon(item *systray.MenuItem, shade desktop.Color) {
	icon, err := desktop.Icon(shade)
	if err != nil {
		log.Println("could not draw the icon:", err)
		return
	}
	item.SetIcon(icon)
}

func notify(message string) {
	err := exec.Command("notify-send", "--app-name=servwatch", "servwatch", message).Run()
	if err != nil {
		log.Println("could not show a notification:", err)
	}
}
