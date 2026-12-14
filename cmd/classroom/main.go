package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Kangaro0o/AI_Lession/internal/server"
	"github.com/Kangaro0o/AI_Lession/internal/state"
	"github.com/Kangaro0o/AI_Lession/internal/store"
	"github.com/Kangaro0o/AI_Lession/web"
)

func main() {
	var (
		portFlag   = flag.Int("port", 0, "HTTP port (default: first free 8100-8110)")
		httpsFlag  = flag.Int("https-port", 0, "HTTPS port (default: first free 8443-8453)")
		dataFlag   = flag.String("data", "", "data directory (default: <exe>/data)")
		photosFlag = flag.String("photos", "", "photo directory (default: <exe>/photos)")
		noOpen     = flag.Bool("no-open", false, "do not open the teacher page")
		noHTTPS    = flag.Bool("no-https", false, "do not start the HTTPS casting listener")
		noSingle   = flag.Bool("no-single-check", false, "skip the already-running check")
		noAutoExit = flag.Bool("no-auto-exit", false, "keep running after the lesson is exported")
	)
	flag.Parse()

	baseDir := executableDir()
	dataDir := *dataFlag
	if dataDir == "" {
		dataDir = filepath.Join(baseDir, "data")
	}
	photosDir := *photosFlag
	if photosDir == "" {
		photosDir = filepath.Join(baseDir, "photos")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		fatal("无法创建数据目录 %s：%v", dataDir, err)
	}
	if err := os.MkdirAll(photosDir, 0o755); err != nil {
		fatal("无法创建照片目录 %s：%v", photosDir, err)
	}

	ips := server.LANIPs()
	ip := ips[0]

	// Probe for an existing instance before touching the database; otherwise a
	// second launch would reset the running lesson's live controls.
	if !*noSingle {
		if kind, port := server.FindRunning(8100, 8110); kind != "" {
			if kind == "self" {
				fmt.Println("========================================================")
				fmt.Println("  《光源》互动课堂已经在运行了，不用再开一个。")
				fmt.Printf("  教师一体机大屏：http://%s:%d/teacher\n", ip, port)
				fmt.Printf("  学生平板答题页：http://%s:%d\n", ip, port)
				fmt.Println("========================================================")
				fmt.Println("  已为你打开大屏页面，本窗口 3 秒后自动关闭。")
				_ = server.OpenBrowser(fmt.Sprintf("http://127.0.0.1:%d/teacher", port))
				time.Sleep(3 * time.Second)
				return
			}
			fmt.Println("============================================================")
			fmt.Printf("  另一套互动课堂正在运行（端口 %d）。\n", port)
			fmt.Println("  两个版本不能同时开，请先关掉那个窗口，再启动本程序。")
			fmt.Println("============================================================")
			time.Sleep(8 * time.Second)
			return
		}
	}

	st, err := store.Open(filepath.Join(dataDir, "classroom.db"))
	if err != nil {
		fatal("打开数据库失败：%v", err)
	}
	defer st.Close()

	mgr, err := state.NewManager(st)
	if err != nil {
		fatal("读取课堂数据失败：%v", err)
	}
	// Same as the original program: answers survive a restart, but the live
	// controls start fresh.
	mgr.ResetEphemeral()

	low, high := 8100, 8110
	if *portFlag > 0 {
		low, high = *portFlag, *portFlag
	}
	ln, port, err := server.ListenHTTP(low, high)
	if err != nil {
		fatal("端口被占用，请关闭占用 %d-%d 的程序后重试：%v", low, high, err)
	}
	studentURL := fmt.Sprintf("http://%s:%d", ip, port)
	mgr.SetServerInfo(studentURL, state.SiteName, state.GroupMax)

	var httpSrv *http.Server
	var httpsSrv *http.Server
	done := make(chan struct{})
	var doneOnce sync.Once
	closeDone := func() { doneOnce.Do(func() { close(done) }) }

	// The LAN address can change while the program runs (the teacher may
	// start the program first and join the phone hotspot afterwards).  Keep
	// the QR code address in sync so a stale IP does not strand the tablets.
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		current := ip
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				next := server.LANIPs()
				if len(next) == 0 || next[0] == current {
					continue
				}
				current = next[0]
				mgr.SetStudentURL(fmt.Sprintf("http://%s:%d", current, port))
				log.Printf("[提示] 网络地址已更新为 %s，二维码已同步", current)
			}
		}
	}()

	cfg := server.Config{
		WebFS:     web.FS,
		BaseDir:   baseDir,
		DataDir:   dataDir,
		PhotosDir: photosDir,
		Site:      state.SiteName,
		GroupMax:  state.GroupMax,
		HTTPPort:  port,
		Manager:   mgr,
		AutoExit:  !*noAutoExit,
	}
	if !*noAutoExit {
		cfg.OnFinish = func(string) {
			go func() {
				time.Sleep(9 * time.Second)
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if httpSrv != nil {
					_ = httpSrv.Shutdown(ctx)
				}
				if httpsSrv != nil {
					_ = httpsSrv.Shutdown(ctx)
				}
				closeDone()
			}()
		}
	}

	srv, err := server.New(cfg)
	if err != nil {
		fatal("启动服务失败：%v", err)
	}

	httpsPort := 0
	if !*noHTTPS {
		certPath, keyPath, err := server.EnsureCert(dataDir, append(ips, "127.0.0.1"))
		if err != nil {
			log.Printf("[提示] https 证书生成失败：%v", err)
		} else {
			hLow, hHigh := 8443, 8453
			if *httpsFlag > 0 {
				hLow, hHigh = *httpsFlag, *httpsFlag
			}
			httpsPort, httpsSrv, err = server.StartHTTPS(srv.HTTPSHandler(), hLow, hHigh, certPath, keyPath)
			if err != nil {
				log.Printf("[提示] https 端口没起来：%v", err)
				httpsPort = 0
			}
		}
	}

	fmt.Println("====================================================")
	fmt.Println("  《光源》互动课堂已启动，请勿关闭本窗口")
	fmt.Printf("  教师一体机大屏：http://%s:%d/teacher\n", ip, port)
	fmt.Printf("  学生平板答题页：http://%s:%d\n", ip, port)
	if len(ips) > 1 {
		fmt.Printf("  本机其它地址：%s\n", strings.Join(ips[1:], "、"))
	}
	fmt.Printf("  本机打开：http://127.0.0.1:%d/teacher\n", port)
	if httpsPort > 0 {
		srv.SetHTTPSURL(fmt.Sprintf("https://%s:%d", ip, httpsPort))
		fmt.Printf("  手机浏览器投屏：https://%s:%d/cast\n", ip, httpsPort)
		fmt.Println("    （手机第一次打开会提示证书不受信任，点“高级 → 继续前往”即可）")
	} else {
		fmt.Println("  提示：https 没起来 —— 手机浏览器直接投屏用不了，")
		fmt.Println("        装“课堂投屏手机”App 投屏不受影响。")
	}
	fmt.Println("====================================================")

	if !*noOpen {
		if err := server.OpenBrowser(fmt.Sprintf("http://127.0.0.1:%d/teacher", port)); err != nil {
			log.Printf("[提示] 自动打开浏览器失败：%v", err)
		} else {
			fmt.Println("  已自动打开教师大屏页面（浏览器）")
		}
	}

	httpSrv = &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("[错误] HTTP 服务退出：%v", err)
			closeDone()
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
		fmt.Println("\n已停止。")
	case <-done:
		fmt.Println("\n  本节课已结束，数据已导出，互动课堂已关闭。")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	if httpsSrv != nil {
		_ = httpsSrv.Shutdown(ctx)
	}
}

func executableDir() string {
	exe, err := os.Executable()
	if err == nil {
		if p, err := filepath.EvalSymlinks(exe); err == nil {
			exe = p
		}
		return filepath.Dir(exe)
	}
	wd, _ := os.Getwd()
	return wd
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	fmt.Println("按回车退出...")
	_, _ = fmt.Scanln()
	os.Exit(1)
}
