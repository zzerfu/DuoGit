package main

import (
	"embed"
	"log"
	"runtime"

	"duogit/internal/domain"
	"duogit/internal/service"
	"duogit/internal/store"
	"duogit/internal/syncer"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[domain.RepoPair](syncer.EventRepoUpdated)
	application.RegisterEvent[domain.TaskProgressEvent](syncer.EventTaskUpdated)
	application.RegisterEvent[domain.LogEvent](syncer.EventLog)
	application.RegisterEvent[domain.QueueStateEvent](syncer.EventQueueState)
}

func main() {
	creds := store.NewKeyringStore()
	cfgStore, err := store.NewConfigStore("", "")
	if err != nil {
		log.Fatalf("init config store: %v", err)
	}
	stateStore, err := store.NewStateStore("")
	if err != nil {
		log.Fatalf("init state store: %v", err)
	}

	rt := service.NewRuntime(creds, cfgStore, stateStore, nil)
	accountSvc := service.NewAccountService(rt)
	repoSvc := service.NewRepoService(rt)
	syncSvc := service.NewSyncService(rt)

	app := application.New(application.Options{
		Name:        "DuoGit",
		Description: "本地 GitHub ↔ Gitee 仓库与 Release 镜像同步工具\n© 2026 zzerfu",
		Services: []application.Service{
			application.NewService(accountSvc),
			application.NewService(repoSvc),
			application.NewService(syncSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Menu.Set(buildApplicationMenu())
	rt.SetEventSink(service.NewWailsEventSink(app))

	winOpts := application.WebviewWindowOptions{
		Title:     "DuoGit",
		Width:     1240,
		Height:    800,
		MinWidth:  960,
		MinHeight: 640,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 48,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		URL: "/",
	}
	initialCfg, _ := cfgStore.Load()
	configurePlatformWindow(&winOpts, initialCfg.ThemeMode)
	app.Window.NewWithOptions(winOpts)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func buildApplicationMenu() *application.Menu {
	menu := application.NewMenu()

	if runtime.GOOS == "darwin" {
		appSub := menu.AddSubmenu("DuoGit")
		addRoleLabel(appSub, application.About, "关于 DuoGit")
		appSub.AddSeparator()
		addRoleLabel(appSub, application.ServicesMenu, "服务")
		appSub.AddSeparator()
		addRoleLabel(appSub, application.Hide, "隐藏 DuoGit")
		addRoleLabel(appSub, application.HideOthers, "隐藏其他")
		addRoleLabel(appSub, application.ShowAll, "显示全部")
		appSub.AddSeparator()
		addRoleLabel(appSub, application.Quit, "退出 DuoGit")
	}

	fileSub := menu.AddSubmenu("文件")
	if runtime.GOOS == "darwin" {
		addRoleLabel(fileSub, application.CloseWindow, "关闭窗口")
	} else {
		addRoleLabel(fileSub, application.Quit, "退出 DuoGit")
	}

	editSub := menu.AddSubmenu("编辑")
	addRoleLabel(editSub, application.Undo, "撤销")
	addRoleLabel(editSub, application.Redo, "重做")
	editSub.AddSeparator()
	addRoleLabel(editSub, application.Cut, "剪切")
	addRoleLabel(editSub, application.Copy, "复制")
	addRoleLabel(editSub, application.Paste, "粘贴")
	addRoleLabel(editSub, application.Delete, "删除")
	addRoleLabel(editSub, application.SelectAll, "全选")
	if runtime.GOOS == "darwin" {
		editSub.AddSeparator()
		speechSub := editSub.AddSubmenu("语音")
		addRoleLabel(speechSub, application.StartSpeaking, "开始朗读")
		addRoleLabel(speechSub, application.StopSpeaking, "停止朗读")
	}

	viewSub := menu.AddSubmenu("显示")
	addRoleLabel(viewSub, application.Reload, "重新加载")
	addRoleLabel(viewSub, application.ForceReload, "强制重新加载")
	viewSub.AddSeparator()
	addRoleLabel(viewSub, application.ResetZoom, "实际大小")
	addRoleLabel(viewSub, application.ZoomIn, "放大")
	addRoleLabel(viewSub, application.ZoomOut, "缩小")
	viewSub.AddSeparator()
	addRoleLabel(viewSub, application.ToggleFullscreen, "切换全屏幕")

	windowSub := menu.AddSubmenu("窗口")
	if winItem := menu.FindByLabel("窗口"); winItem != nil {
		winItem.SetRole(application.WindowMenu)
	}
	addRoleLabel(windowSub, application.Minimise, "最小化")
	addRoleLabel(windowSub, application.Zoom, "缩放")
	if runtime.GOOS == "darwin" {
		windowSub.AddSeparator()
		addRoleLabel(windowSub, application.BringAllToFront, "前置全部窗口")
	} else {
		addRoleLabel(windowSub, application.CloseWindow, "关闭窗口")
	}

	helpSub := menu.AddSubmenu("帮助")
	addRoleLabel(helpSub, application.About, "关于 DuoGit")

	return menu
}

func addRoleLabel(m *application.Menu, role application.Role, label string) {
	m.AddRole(role)
	if item := m.FindByRole(role); item != nil && label != "" {
		item.SetLabel(label)
	}
}
