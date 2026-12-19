package scan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"dst-sync/internal/diagnose"
	"dst-sync/internal/snapshot"
)

type Row struct {
	ID, Name, Left, Right, Role, Status, Detail string
	Warning                                     bool
}
type Report struct {
	Name, Label, Meta, Note, Block string
	Required, Issues               int
	ConfigDiff, BuildDiff          bool
	Rows                           []Row
	List                           snapshot.Snapshot
}

func (r *Report) finish() {
	for _, m := range r.Rows {
		if m.Role == "联机必需" {
			r.Required++
		}
		if m.Warning {
			r.Issues++
		}
	}
	slices.SortStableFunc(r.Rows, func(a, b Row) int {
		if a.Warning != b.Warning {
			if a.Warning {
				return -1
			}
			return 1
		}
		if (a.Role == "联机必需") != (b.Role == "联机必需") {
			if a.Role == "联机必需" {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}
func when(s string) string {
	t, e := time.Parse(time.RFC3339, s)
	if e != nil {
		return "时间待确认"
	}
	return t.Local().Format("2006-01-02  15:04")
}
func Server(ctx context.Context, p Paths) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if p.Cluster == "" {
		return Report{}, errors.New("未找到服务器存档，请点击「选择存档」指定文件夹")
	}
	label := filepath.Base(p.Cluster)
	r := Report{Name: cleanName(setting(metadata(filepath.Join(p.Cluster, "cluster.ini")), "cluster_name")), Label: "历史快照"}
	if r.Name == "" {
		r.Name = label
	}
	shards := []string{"Master"}
	if present(filepath.Join(p.Cluster, "Caves")) {
		shards = append(shards, "Caves")
	}
	worlds := make([]diagnose.World, len(shards))
	ids := map[string]bool{}
	var masterConfig string
	for i, shard := range shards {
		path := filepath.Join(p.Cluster, shard)
		text, err := ReadLog(filepath.Join(path, "server_log.txt"))
		if err != nil {
			return Report{}, fmt.Errorf("无法读取 %s 的 server_log.txt，请检查存档位置", shard)
		}
		w := diagnose.ParseWorld(text)
		worlds[i] = w
		config := metadata(filepath.Join(path, "modoverrides.lua"))
		if i == 0 {
			masterConfig = config
		} else if config != masterConfig {
			r.ConfigDiff = true
		}
		mods, ok := enabled(config)
		if !ok || len(mods) != len(w.Mods) || w.Conflict || !w.Loaded || w.Build == "" || w.Started == "" || len(w.Mods) == 0 {
			r.Block = "配置或加载记录不完整，暂不能导出"
		}
		for id := range mods {
			if _, found := w.Mods[id]; !found {
				r.Block = "存档配置和加载记录不同，请重新核对"
			}
		}
		if i == 0 && !w.Stopped {
			r.Label = "日志快照"
		}
		if i > 0 {
			t, _ := time.Parse(time.RFC3339, w.Started)
			u, _ := time.Parse(time.RFC3339, worlds[0].Started)
			if w.Build != worlds[0].Build || t.Sub(u).Abs() > 5*time.Minute || w.Stopped != worlds[0].Stopped {
				r.Block = "地面与洞穴的日志可能属于不同会话"
			}
		}
		for id := range w.Mods {
			if !snapshot.ValidID(id) {
				return Report{}, errors.New("日志中的模组编号无效")
			}
			ids[id] = true
		}
	}
	if len(ids) > 512 {
		return Report{}, errors.New("本版最多读取 512 个模组")
	}
	w := worlds[0]
	r.Meta = label + "    /    " + when(w.Started) + "    /    构建 " + w.Build
	if p.Server != "" {
		build := strings.TrimSpace(metadata(filepath.Join(p.Server, "version.txt")))
		if build != "" && build != w.Build {
			r.BuildDiff = true
			r.Meta += "    /    磁盘 " + build
		}
	}
	r.List = snapshot.Snapshot{Schema: 1, App: "322330", Basis: "lastSession", Started: w.Started, Build: w.Build, Mods: []snapshot.Mod{}}
	ugc := p.UGC
	if ugc == "" {
		ugc = filepath.Join(p.Server, "ugc_mods")
	}
	for id := range ids {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		m := w.Mods[id]
		row := Row{ID: id, Name: m.Name, Left: m.Version, Status: "一致", Detail: "地面、洞穴的加载版本与磁盘声明一致。"}
		if len(shards) == 2 {
			other := worlds[1].Mods[id]
			row.Right = other.Version
			if row.Name == "" {
				row.Name = other.Name
			}
			if m.Version == "" || diagnose.Norm(m.Version) != diagnose.Norm(other.Version) {
				row.Warning = true
				row.Status = "世界差异"
				row.Detail = "地面与洞穴的加载记录不同，请先统一服务器。"
			}
		} else {
			row.Status = "已核对"
			row.Detail = "当前为单世界存档，仅核对地面版本。"
		}
		for i, shard := range shards {
			var d disk
			if p.Server != "" {
				d = lookup(filepath.Join(ugc, label, shard, "content", "322330"), filepath.Join(p.Server, "mods"), id)
			}
			if i == 0 {
				row.Role = d.Role
			}
			if !row.Warning && (!d.Exists || d.Duplicate || d.Role == "" || d.Role != row.Role || d.Version == "") {
				row.Warning = true
				row.Status = "待核对"
				row.Detail = "模组目录缺失、重复，或无法确定模组声明。请检查专服路径。"
			}
			if !row.Warning && diagnose.Norm(d.Version) != diagnose.Norm(m.Version) {
				row.Warning = true
				row.Status = "磁盘变化"
				row.Detail = "磁盘版本 " + d.Version + " 与日志不同，请核对更新后的开服记录。"
			}
		}
		if row.Role == "" {
			row.Role = "未知"
		}
		if row.Role == "联机必需" {
			r.List.Mods = append(r.List.Mods, snapshot.Mod{ID: id, Version: m.Version})
		}
		if row.Warning && r.Block == "" {
			r.Block = "存在未确认的版本或范围，请先查看差异"
		}
		r.Rows = append(r.Rows, row)
	}
	sort.Slice(r.List.Mods, func(i, j int) bool {
		a, b := r.List.Mods[i].ID, r.List.Mods[j].ID
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
	r.finish()
	r.Note = fmt.Sprintf("地面与洞穴版本一致，导出仅包含 %d 个联机必需模组", r.Required)
	if len(shards) == 1 {
		r.Note = fmt.Sprintf("单世界存档，导出包含 %d 个联机必需模组", r.Required)
	}
	if r.BuildDiff {
		r.Note = "专服构建已变化，导出的清单仅供历史对照"
	}
	if r.ConfigDiff {
		r.Note = "两世界的配置文件内容不同，导出仅包含必需模组版本"
	}
	if r.Issues > 0 {
		r.Note = fmt.Sprintf("%d 项需要核对，点击对应模组查看详情", r.Issues)
	}
	if r.Block != "" {
		r.Note = r.Block
	}
	return r, nil
}

func Player(ctx context.Context, p Paths, x snapshot.Snapshot) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if p.Game == "" {
		return Report{}, errors.New("未能确定游戏目录，请点击「游戏目录」选择安装文件夹")
	}
	r := Report{Name: "玩家模组核对", Label: "离线对照", List: x, Meta: when(x.Started) + "    /    清单构建 " + x.Build}
	localBuild := strings.TrimSpace(metadata(filepath.Join(p.Game, "version.txt")))
	if localBuild != "" {
		r.Meta += "    /    本机 " + localBuild
	}
	for _, m := range x.Mods {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		d := lookup(p.Workshop, filepath.Join(p.Game, "mods"), m.ID)
		row := Row{ID: m.ID, Name: d.Name, Left: m.Version, Right: d.Version, Role: "联机必需", Warning: true}
		if row.Name == "" {
			row.Name = "workshop-" + m.ID
		}
		switch {
		case d.Duplicate:
			row.Status = "重复目录"
			row.Detail = "发现多份同编号模组，请检查游戏实际加载的目录。"
		case !d.Exists:
			row.Status = "未找到"
			row.Detail = "未找到解包后的模组信息。请打开工坊检查订阅和下载进度。"
		case d.Version == "":
			row.Status = "待核对"
			row.Detail = "无法安全确定版本，请检查动态声明、目录链接和读取权限。"
		case diagnose.Norm(d.Version) != diagnose.Norm(m.Version):
			row.Status = "版本不同"
			row.Detail = "版本与房主清单不同。请核对最新工坊和开服记录，勿直接降级。"
		case m.Hash != "":
			row.Status = "待验文件"
			row.Detail = "版本相同，清单还要求文件摘要。本原型暂不判定文件一致。"
		default:
			row.Warning = false
			row.Status = "一致"
			row.Detail = "本机声明与清单版本相同，仅完成离线版本核对。"
		}
		r.Rows = append(r.Rows, row)
	}
	r.finish()
	r.Note = fmt.Sprintf("版本一致 %d 项，待核对 %d 项", len(r.Rows)-r.Issues, r.Issues)
	if localBuild == "" {
		r.Note += "   ·   本机游戏构建未知"
		r.Block = "本机游戏构建未知"
	} else if x.Build != localBuild {
		r.Note += "   ·   清单和本机游戏构建不同"
		r.Block = "游戏构建不同"
	}
	return r, nil
}

func WriteList(path string, x snapshot.Snapshot) error {
	b, e := snapshot.Encode(x)
	if e != nil {
		return e
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return errors.New("请使用 .json 文件名")
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("保存失败，请选择可写目录和未使用的文件名")
	}
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil || ce != nil {
		os.Remove(path)
		return errors.New("清单写入失败")
	}
	return nil
}
