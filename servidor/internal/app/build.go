package app

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/metrics"
)

const appScanTTL = 2 * time.Minute

// collectors devolve os coletores: os injetados ou sistema + NVIDIA.
func collectors(o Options) []metrics.Collector {
	if o.Collectors != nil {
		return o.Collectors
	}
	cs := []metrics.Collector{
		metrics.NewSystemCollector(),
		metrics.NewNvidiaCollector(o.Platform.NVML, o.Clock),
		metrics.NewTopProcs(runtime.NumCPU()),
		metrics.NewPower(),
	}
	if o.Platform.GOOS == "windows" {
		cs = append(cs, metrics.NewWSL())
	}
	return cs
}

// buildActions monta registro em arquivo, catálogos, executores, aprovações e serviço.
// AllowFree nasce desligado: o comando livre só liga pela página de administração.
func buildActions(o Options, tabs actions.Tabs) (*actions.Service, error) {
	reg, err := actions.NewFileRegistry(filepath.Join(o.DataDir, actionsDB))
	if err != nil {
		return nil, err
	}
	appr := actions.NewApprovals(reg)
	appr.SetAllowFree(false)
	// Volume e mudo são lidos uma vez por ciclo. A cópia preserva a original.
	plat := *o.Platform
	audio := &actions.CachedAudio{AudioBackend: plat.Audio}
	plat.Audio = audio
	p := &plat
	cat := actions.CombineCatalogs{
		p.Apps,
		actions.MediaCatalog{},
		actions.AudioCatalog{Backend: p.Audio, Apps: p.Apps, Index: p.Apps},
		actions.MicCatalog{Backend: p.Mic},
		actions.PowerCatalog{WSL: p.GOOS == "windows"},
	}
	if p.GOOS == "windows" {
		cat = append(cat, actions.A11yCatalog{})
	}
	procs := &actions.CachedProcs{Inner: actions.GopsutilProcs{}}
	svc := actions.NewService(reg, cat, executors(p, procs, tabs), appr)
	presets, err := actions.OpenPresets(filepath.Join(o.DataDir, "presets.json"))
	if err != nil {
		return nil, err
	}
	svc.SetPresets(presets)
	svc.SetRefresh(func() {
		procs.Reset()
		audio.Reset()
	})
	svc.SetIcons(p.Apps.Icon)
	svc.SetFavicons((&actions.Favicons{}).Get)
	return svc, nil
}

func executors(p *Platform, procs *actions.CachedProcs, tabs actions.Tabs) []actions.Executor {
	run := actions.OSRunner{}
	return []actions.Executor{
		&actions.AppExecutor{Index: p.Apps, Runner: run, Procs: actions.GopsutilProcs{}, Term: p.Term, Windows: p.Win, Packaged: p.Packaged, Watch: procs},
		actions.MediaExecutor{Backend: p.Media},
		actions.URLExecutor{Runner: run, GOOS: p.GOOS, Browsers: p.Apps, Tabs: tabs, Raise: actions.BrowserRaiser(actions.GopsutilProcs{}, p.Win)},
		actions.HotkeyExecutor{Backend: p.Hotkey},
		actions.ExecExecutor{Runner: run, Timeout: actions.ExecTimeout},
		actions.VolumeExecutor{Backend: p.Audio},
		actions.MuteExecutor{Backend: p.Audio},
		actions.AppVolumeExecutor{Backend: p.Audio, Index: p.Apps, Procs: procs},
		actions.A11yExecutor{Keys: p.Hotkey, Procs: procs},
		actions.MicExecutor{Backend: p.Mic},
		actions.MicMuteExecutor{Backend: p.Mic},
		actions.NewPowerExecutor(run, p.GOOS, os.Getenv("SystemRoot")),
	}
}
