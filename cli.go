//go:build cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"vencordinstaller/buildinfo"

	"github.com/fatih/color"
)

var discords []any
var interactive = false
var ansiSupported = false

var (
	styleBold       = color.New(color.Bold)
	styleFaint      = color.New(color.Faint)
	styleCyan       = color.New(color.FgCyan)
	styleBoldCyan   = color.New(color.FgCyan, color.Bold)
	styleGreen      = color.New(color.FgGreen)
	styleRed        = color.New(color.FgRed)
	styleYellow     = color.New(color.FgYellow)
	styleBoldYellow = color.New(color.FgYellow, color.Bold)
)

func selectArrowIcon() string {
	if runtime.GOOS == "windows" {
		return ">"
	}
	return "▸"
}

func checkIcon() string {
	if runtime.GOOS == "windows" {
		return "v"
	}
	return "✔"
}

func crossIcon() string {
	if runtime.GOOS == "windows" {
		return "x"
	}
	return "✗"
}

func isValidBranch(branch string) bool {
	switch branch {
	case "", "stable", "ptb", "canary", "auto":
		return true
	default:
		return false
	}
}

func die(msg string) {
	Log.Error(msg)
	exitFailure()
}

func main() {
	ansiSupported = initAnsiColor()

	// Pre-scan --lang before registering flags so that --help text itself
	// is already translated (flag descriptions are fixed at registration).
	for i, a := range os.Args {
		if a == "--lang" && i+1 < len(os.Args) {
			SetLang(os.Args[i+1])
		} else if strings.HasPrefix(a, "--lang=") {
			SetLang(strings.TrimPrefix(a, "--lang="))
		}
	}

	// Used by log.go init func
	flag.Bool("debug", false, T("Enable debug info", "Включить отладку"))

	var helpFlag = flag.Bool("help", false, T("View usage instructions", "Показать справку"))
	var versionFlag = flag.Bool("version", false, T("View the program version", "Показать версию"))
	var updateSelfFlag = flag.Bool("update-self", false, T("Update me to the latest version", "Обновить меня до последней версии"))
	var installFlag = flag.Bool("install", false, T("Install Vencord", "Установить Vencord"))
	var updateFlag = flag.Bool("repair", false, T("Repair Vencord", "Починить Vencord"))
	var uninstallFlag = flag.Bool("uninstall", false, T("Uninstall Vencord", "Удалить Vencord"))
	var installOpenAsarFlag = flag.Bool("install-openasar", false, T("Install OpenAsar", "Установить OpenAsar"))
	var uninstallOpenAsarFlag = flag.Bool("uninstall-openasar", false, T("Uninstall OpenAsar", "Удалить OpenAsar"))
	var locationFlag = flag.String("location", "", T("The location of the Discord install to modify", "Путь к установке Discord"))
	var branchFlag = flag.String("branch", "", T("The branch of Discord to modify [auto|stable|ptb|canary]", "Ветка Discord [auto|stable|ptb|canary]"))
	var langFlag = flag.String("lang", "", T("UI language [en|ru] (default: auto)", "Язык интерфейса [en|ru] (по умолчанию: авто)"))
	flag.Parse()

	if *helpFlag {
		flag.Usage()
		return
	}

	if *langFlag != "" {
		SetLang(*langFlag)
	}

	if *versionFlag {
		fmt.Println(
			styleBoldCyan.Sprint("Vencord Installer Cli"),
			styleGreen.Sprint(buildinfo.InstallerTag),
			styleFaint.Sprint("("+buildinfo.InstallerGitHash+")"),
		)
		fmt.Println("Copyright (C) 2023 Vendicated and Vencord contributors")
		fmt.Println("License GPLv3+: GNU GPL version 3 or later <https://gnu.org/licenses/gpl.html>.")
		return
	}

	InitGithubDownloader()

	if *updateSelfFlag {
		if !<-SelfUpdateCheckDoneChan {
			die(T("Can't update self because checking for updates failed", "Не могу обновиться: проверка обновлений не удалась"))
		}
		if err := UpdateSelf(); err != nil {
			Log.Error("Failed to update self:", err)
			exitFailure()
		}
		exitSuccess()
	}

	if *locationFlag != "" && *branchFlag != "" {
		die(T("The 'location' and 'branch' flags are mutually exclusive.", "Флаги 'location' и 'branch' взаимоисключающие."))
	}

	if !isValidBranch(*branchFlag) {
		die(T("The 'branch' flag must be one of the following: [auto|stable|ptb|canary]", "Флаг 'branch' должен быть одним из: [auto|stable|ptb|canary]"))
	}

	if *installFlag || *updateFlag {
		if !<-GithubDoneChan {
			die(T(
				"Not "+Ternary(*installFlag, "installing", "updating")+" as fetching release data failed. If this issue persists, see https://vencord.dev/support",
				"Не "+Ternary(*installFlag, "устанавливаю", "обновляю")+": не удалось получить данные релиза. Если проблема сохраняется, обратитесь: https://vencord.dev/support",
			))
		}
	}

	install, uninstall, update, installOpenAsar, uninstallOpenAsar := *installFlag, *uninstallFlag, *updateFlag, *installOpenAsarFlag, *uninstallOpenAsarFlag
	switches := []*bool{&install, &update, &uninstall, &installOpenAsar, &uninstallOpenAsar}
	var discord *DiscordInstall

	if !SliceContainsFunc(switches, func(b *bool) bool { return *b }) {
		interactive = true

		go func() {
			<-SelfUpdateCheckDoneChan
			if IsSelfOutdated {
				Log.Warn(T("Your installer is outdated.", "Ваш установщик устарел."))
				Log.Warn(T("To update, select the 'Update Vencord Installer' option to update, or run with --update-self", "Чтобы обновить, выберите пункт обновления или запустите с --update-self"))
			}
		}()
		choices := []string{
			T("Install Vencord", "Установить Vencord"),
			T("Repair Vencord", "Починить Vencord"),
			T("Uninstall Vencord", "Удалить Vencord"),
			T("Install OpenAsar", "Установить OpenAsar"),
			T("Uninstall OpenAsar", "Удалить OpenAsar"),
			T("View Help Menu", "Справка"),
			T("Update Vencord Installer", "Обновить установщик"),
			T("Quit", "Выход"),
		}
		for {
			install, uninstall, update, installOpenAsar, uninstallOpenAsar = false, false, false, false, false

			_, choice, err := runSelect(T("What would you like to do?", "Что сделать?"), choices, false, false, true)
			handlePromptError(err)

			// NB: compare by index, not by text — labels are translated (RU/EN)
			switch SliceIndex(choices, choice) {
			case 5: // View Help Menu
				flag.Usage()
				exit(0)
			case 7: // Quit
				return
			case 6: // Update Vencord Installer
				if err := UpdateSelf(); err != nil {
					Log.Error(T("Failed to update self:", "Не удалось обновиться:"), err)
					exitFailure()
				}
				exitSuccess()
			}

			*switches[SliceIndex(choices, choice)] = true

			action := "patch"
			if uninstall {
				action = "unpatch"
			} else if update {
				action = "repair"
			}

			selected, err := promptDiscord(action, *locationFlag, *branchFlag, true)
			if errors.Is(err, errBack) {
				continue
			}
			handlePromptError(err)

			discord = selected
			break
		}
	}

	var err error
	var errSilent error
	if install {
		if discord == nil {
			discord, err = promptDiscord("patch", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		errSilent = discord.patch()
	} else if uninstall {
		if discord == nil {
			discord, err = promptDiscord("unpatch", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		errSilent = discord.unpatch()
	} else if update {
		if discord == nil {
			discord, err = promptDiscord("repair", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		Log.Info(T("Downloading latest Vencord files...", "Скачиваю последние файлы Vencord..."))
		err = installLatestBuilds()
		if err == nil {
			Log.Info("Done!")
			errSilent = discord.patch()
		}
	} else if installOpenAsar {
		if discord == nil {
			discord, err = promptDiscord("patch", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		if !discord.IsOpenAsar() {
			err = discord.InstallOpenAsar()
		} else {
			die(T("OpenAsar already installed", "OpenAsar уже установлен"))
		}
	} else if uninstallOpenAsar {
		if discord == nil {
			discord, err = promptDiscord("patch", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		if discord.IsOpenAsar() {
			err = discord.UninstallOpenAsar()
		} else {
			die(T("OpenAsar not installed", "OpenAsar не установлен"))
		}
	}

	if err != nil {
		if discord != nil {
			discord.ClearPendingRelaunch()
		}
		Log.Error(err)
		exitFailure()
	}
	if errSilent != nil {
		if discord != nil {
			discord.ClearPendingRelaunch()
		}
		exitFailure()
	}

	if discord != nil {
		handleCliPostPatchRelaunch(discord, interactive || (*locationFlag == "" && *branchFlag == ""))
	}

	exitSuccess()
}

func isStdinTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func handleCliPostPatchRelaunch(di *DiscordInstall, canPrompt bool) {
	name := branchDisplayName(di.branch)

	if runtime.GOOS == "windows" {
		relaunched, err := di.RelaunchKilled()
		if err != nil {
			Log.Warn("Failed to relaunch", name+":", err)
		} else if relaunched {
			Log.Info("Relaunched", name)
		}
		return
	}

	if !canPrompt || !isStdinTerminal() {
		return
	}

	running := di.FindRunning()
	if running == nil {
		return
	}

	_, choice, err := runSelect(
		name+" is currently running. Would you like to relaunch it?",
		[]string{"Yes", "No"},
		false,
		true,
		false,
	)
	handlePromptError(err)

	if choice == "Yes" {
		Log.Info("Relaunching", name+"...")
		if err := di.Relaunch(running); err != nil {
			Log.Warn("Failed to relaunch", name+":", err)
		}
	}
}

func exit(status int) {
	if runtime.GOOS == "windows" && IsDoubleClickRun() && interactive {
		fmt.Print(T("Press Enter to exit", "Нажмите Enter для выхода"))
		var b byte
		_, _ = fmt.Scanf("%v", &b)
	}
	os.Exit(status)
}

func exitSuccess() {
	if runtime.GOOS == "windows" {
		color.HiGreen(T("Success!", "Успешно!"))
	} else {
		color.HiGreen(T("✔ Success!", "✔ Успешно!"))
	}
	exit(0)
}

func exitFailure() {
	if runtime.GOOS == "windows" {
		color.HiRed(T(
			"Failed! If this issue persists, see https://vencord.dev/support",
			"Ошибка! Если проблема сохраняется, обратитесь: https://vencord.dev/support",
		))
	} else {
		color.HiRed(T(
			"✗ Failed! If this issue persists, see https://vencord.dev/support",
			"✗ Ошибка! Если проблема сохраняется, обратитесь: https://vencord.dev/support",
		))
	}
	exit(1)
}

func handlePromptError(err error) {
	if errors.Is(err, errCanceled) {
		exit(0)
	}

	Log.FatalIfErr(err)
}

func promptDiscord(action, dir, branch string, allowBack bool) (*DiscordInstall, error) {
	discords = FindDiscords()

	if branch == "auto" {
		for _, b := range []string{"stable", "canary", "ptb"} {
			for _, discord := range discords {
				install := discord.(*DiscordInstall)
				if install.branch == b {
					return install, nil
				}
			}
		}
		die(T(
			"No Discord install found. Before proceeding, make sure Discord is installed. snap is not supported!",
			"Установка Discord не найдена. Перед продолжением убедитесь, что Discord установлен. snap не поддерживается!",
		))
	}

	if branch != "" {
		for _, discord := range discords {
			install := discord.(*DiscordInstall)
			if install.branch == branch {
				return install, nil
			}
		}
		die(T("Discord "+branch+" not found", "Discord "+branch+" не найден"))
	}

	if dir != "" {
		if discord := ParseDiscord(dir, branch); discord != nil {
			return discord, nil
		}

		if discord := ParseDiscordNew(dir, branch, strings.Contains(dir, "com.discordapp")); discord != nil {
			return discord, nil
		}

		die(dir + T(" is not a valid Discord install. Hint: snap is not supported", " — не установка Discord. Подсказка: snap не поддерживается"))
	}

	for {
		idx, err := runDiscordSelect(action, discords, allowBack)
		if err != nil {
			return nil, err
		}

		if idx < len(discords) {
			selected := discords[idx].(*DiscordInstall)
			discords = FindDiscords()
			if refreshed, _ := findMatchingInstall(discords, selected); refreshed != nil {
				return refreshed, nil
			}
			return selected, nil
		}

		custom, err := runCustomLocation()
		if errors.Is(err, errBack) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return custom, nil
	}
}

func truncateEnd(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 0 {
		return ""
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-3]) + "..."
}

func truncateMiddle(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return truncateEnd(s, maxLen)
	}
	remaining := maxLen - 3
	left := remaining / 2
	right := remaining - left
	return string(runes[:left]) + "..." + string(runes[len(runes)-right:])
}

func findWrapBreak(runes []rune, limit int) int {
	if limit >= len(runes) {
		return len(runes)
	}

	minBreak := limit / 2
	for i := limit - 1; i >= minBreak; i-- {
		if runes[i] == '/' || runes[i] == '\\' || runes[i] == ' ' {
			return i + 1
		}
	}

	return limit
}

func wrapDetailLine(label, value string, maxWidth int, valueStyle *color.Color) string {
	prefix := "  " + label + ": "
	continuationIndent := "    "
	runes := []rune(value)

	styleVal := func(s string) string {
		if valueStyle != nil {
			return valueStyle.Sprint(s)
		}
		return s
	}

	if len([]rune(prefix))+len(runes) <= maxWidth {
		return "  " + styleFaint.Sprint(label+":") + " " + styleVal(value)
	}

	var lines []string
	firstLimit := maxWidth - len([]rune(prefix))
	if firstLimit >= 8 {
		end := findWrapBreak(runes, firstLimit)
		lines = append(lines, "  "+styleFaint.Sprint(label+":")+" "+styleVal(string(runes[:end])))
		runes = runes[end:]
	} else {
		lines = append(lines, styleFaint.Sprint(truncateEnd("  "+label+":", maxWidth)))
	}

	contLimit := maxWidth - len([]rune(continuationIndent))
	if contLimit < 1 {
		contLimit = 1
	}

	for len(runes) > 0 {
		end := findWrapBreak(runes, contLimit)
		lines = append(lines, continuationIndent+styleVal(string(runes[:end])))
		runes = runes[end:]
	}

	return strings.Join(lines, "\n")
}

func runSelect(label string, items []string, allowBack, yesNo, watchUpdate bool) (int, string, error) {
	buildItems := func(maxItemWidth, _ int) ([]selectItem, bool) {
		out := make([]selectItem, len(items))
		for i, item := range items {
			text := truncateEnd(item, maxItemWidth)
			out[i] = selectItem{
				active:   styleBoldCyan.Sprint(text),
				inactive: text,
				selected: text,
			}
		}
		return out, false
	}

	finalModel, err := runProgram(newSelectModel(label, len(items), buildItems, allowBack, yesNo, watchUpdate))
	if err != nil {
		return 0, "", err
	}

	m := finalModel.(selectModel)
	if m.canceled {
		return 0, "", errCanceled
	}
	if m.wentBack {
		return 0, "", errBack
	}

	return m.cursor, items[m.cursor], nil
}

func runDiscordSelect(action string, installs []any, allowBack bool) (int, error) {
	buildItems := func(maxItemWidth, maxWidth int) ([]selectItem, bool) {
		anyTruncated := false
		out := make([]selectItem, 0, len(installs)+1)
		for _, d := range installs {
			item, truncated := formatDiscordSelectItem(d.(*DiscordInstall), maxItemWidth, maxWidth)
			if truncated {
				anyTruncated = true
			}
			out = append(out, item)
		}

		custom := truncateEnd("Custom Location", maxItemWidth)
		out = append(out, selectItem{
			active:   styleBoldCyan.Sprint(custom),
			inactive: custom,
			selected: custom,
		})
		return out, anyTruncated
	}

	finalModel, err := runProgram(newSelectModel(
		"Select Discord install to "+action,
		len(installs)+1,
		buildItems,
		allowBack,
		false,
		false,
	))
	if err != nil {
		return 0, err
	}

	m := finalModel.(selectModel)
	if m.canceled {
		return 0, errCanceled
	}
	if m.wentBack {
		return 0, errBack
	}

	return m.cursor, nil
}

func runCustomLocation() (*DiscordInstall, error) {
	finalModel, err := runProgram(newCustomLocationModel())
	if err != nil {
		return nil, err
	}

	m := finalModel.(customLocationModel)
	if m.canceled {
		return nil, errCanceled
	}
	if m.wentBack {
		return nil, errBack
	}

	return m.result, nil
}

func formatDiscordSelectItem(install *DiscordInstall, maxItemWidth, maxDetailWidth int) (selectItem, bool) {
	branch := branchDisplayName(install.branch)
	sep := " - "
	badge := ""
	if install.isPatched {
		badge = " [Vencord Installed]"
	}

	full := branch + sep + install.path + badge
	if len([]rune(full)) <= maxItemWidth {
		return selectItem{
			active:   styleBoldCyan.Sprint(branch) + styleCyan.Sprint(sep+install.path) + styleGreen.Sprint(badge),
			inactive: styleBold.Sprint(branch) + styleFaint.Sprint(sep+install.path) + styleGreen.Sprint(badge),
			selected: full,
		}, false
	}

	availPath := maxItemWidth - len([]rune(branch)) - len([]rune(sep)) - len([]rune(badge))
	var active, inactive, selected string
	suffixCut := false
	if availPath >= 10 {
		shortPath := truncateMiddle(install.path, availPath)
		active = styleBoldCyan.Sprint(branch) + styleCyan.Sprint(sep+shortPath) + styleGreen.Sprint(badge)
		inactive = styleBold.Sprint(branch) + styleFaint.Sprint(sep+shortPath) + styleGreen.Sprint(badge)
		selected = branch + sep + shortPath + badge
	} else {
		truncated := truncateEnd(full, maxItemWidth)
		active = styleBoldCyan.Sprint(truncated)
		inactive = truncated
		selected = truncated
		suffixCut = install.isPatched
	}

	details := wrapDetailLine("Path", install.path, maxDetailWidth, nil)
	if suffixCut {
		details += "\n" + wrapDetailLine("Status", "Vencord Installed", maxDetailWidth, styleGreen)
	}

	return selectItem{
		active:   active,
		inactive: inactive,
		selected: selected,
		details:  details,
	}, true
}

func InstallLatestBuilds() error {
	if IsDevInstall {
		return nil
	}

	return installLatestBuilds()
}

func HandleScuffedInstall() {
	_, _ = styleBoldYellow.Println(T("Hold On!", "Стоп!"))
	_, _ = styleYellow.Println(T("You have a broken Discord Install.", "У вас сломанная установка Discord."))
	_, _ = styleYellow.Println(T("Please reinstall Discord before proceeding!", "Переустановите Discord перед продолжением!"))
	_, _ = styleYellow.Println(T("Otherwise, Vencord will likely not work.", "Иначе Vencord скорее всего не будет работать."))
}
