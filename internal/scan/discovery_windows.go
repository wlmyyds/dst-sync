package scan

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type Paths struct {
	Documents, Cluster, Server, UGC, Game, Workshop, Panel string
}

var (
	// libraryfolders.vdf 同时兼容新版 "path" 字段和旧版数字序号条目
	libraryRE = regexp.MustCompile(`(?i)"(?:path|[0-9]+)"\s+"([^"]+)"`)
	dirRE     = regexp.MustCompile(`(?i)"installdir"\s+"([^"]+)"`)
	updatedRE = regexp.MustCompile(`(?i)"LastUpdated"\s+"([0-9]+)"`)
)

// steamContainers 是可能存放 Steam 根目录或游戏库的常见顶层文件夹
var steamContainers = map[string]bool{
	"games": true, "game": true, "apps": true, "app": true,
	"program files": true, "program files (x86)": true,
	"software": true, "soft": true, "steam": true, "steamlibrary": true,
	"tools": true, "storage": true,
}

// scanSkipped 避免兜底扫描进入系统目录和用户目录
var scanSkipped = map[string]bool{
	"windows": true, "$recycle.bin": true, "system volume information": true,
	"programdata": true, "users": true, "perflogs": true, "recovery": true,
	"msocache": true, "config.msi": true, "documents and settings": true,
	"intel": true, "amd": true, "nvidia": true, "$winreagent": true,
}

var (
	errGameFolder    = errors.New(`所选文件夹不是饥荒联机版游戏目录，请选择 steamapps\common\Don't Starve Together 文件夹`)
	errServerFolder  = errors.New(`所选文件夹不是专服安装目录，请选择 Don't Starve Together Dedicated Server 文件夹`)
	errClusterFolder = errors.New("所选文件夹不是服务器存档，请选择包含 Master 和 Caves 的存档文件夹")
)

type installed struct {
	dir     string
	updated int64
}

// manifestInfo 读取安装清单中的目录和更新时间，清单缺失或目录不存在时返回 false
func manifestInfo(apps, id string) (installed, bool) {
	src := metadata(filepath.Join(apps, "appmanifest_"+id+".acf"))
	m := dirRE.FindStringSubmatch(src)
	if len(m) < 2 || !filepath.IsLocal(m[1]) {
		return installed{}, false
	}
	dir := filepath.Join(apps, "common", m[1])
	if !present(dir) {
		return installed{}, false
	}
	var updated int64
	if u := updatedRE.FindStringSubmatch(src); len(u) == 2 {
		updated, _ = strconv.ParseInt(u[1], 10, 64)
	}
	return installed{dir: dir, updated: updated}, true
}

// fallbackInstall 在安装清单缺失时按默认安装目录名和目录特征识别
func fallbackInstall(apps, id string) (installed, bool) {
	switch id {
	case "322330":
		dir := filepath.Join(apps, "common", "Don't Starve Together")
		if isGameDir(dir) {
			return installed{dir: dir}, true
		}
	case "343050":
		dir := filepath.Join(apps, "common", "Don't Starve Together Dedicated Server")
		if isServerDir(dir) {
			return installed{dir: dir}, true
		}
	}
	return installed{}, false
}

// findInstall 在多个库中按 LastUpdated 选最新安装，避免旧库残留目录被优先选中
func findInstall(libs []string, id string) string {
	best := installed{updated: -1}
	seen := map[string]bool{}
	for _, lib := range libs {
		apps := filepath.Join(lib, "steamapps")
		v, ok := manifestInfo(apps, id)
		if !ok {
			v, ok = fallbackInstall(apps, id)
		}
		if !ok {
			continue
		}
		clean := filepath.Clean(v.dir)
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		if best.dir == "" || v.updated > best.updated || v.updated == best.updated && strings.ToLower(clean) < strings.ToLower(best.dir) {
			best = installed{dir: clean, updated: v.updated}
		}
	}
	return best.dir
}

func hasClientExe(dir string) bool {
	return present(filepath.Join(dir, "bin64", "dontstarve_steam_x64.exe")) || present(filepath.Join(dir, "bin", "dontstarve_steam.exe"))
}

func hasServerExe(dir string) bool {
	return present(filepath.Join(dir, "bin64", "dontstarve_dedicated_server_nullrenderer_x64.exe")) || present(filepath.Join(dir, "bin", "dontstarve_dedicated_server_nullrenderer.exe"))
}

// isGameDir 识别客户端安装目录；客户端目录也带有专服用 nullrenderer 可执行文件
func isGameDir(dir string) bool {
	if !present(filepath.Join(dir, "version.txt")) {
		return false
	}
	if hasClientExe(dir) {
		return present(filepath.Join(dir, "data")) || present(filepath.Join(dir, "mods"))
	}
	if hasServerExe(dir) {
		return false
	}
	return present(filepath.Join(dir, "data")) && present(filepath.Join(dir, "mods"))
}

func isServerDir(dir string) bool {
	if hasClientExe(dir) || !present(filepath.Join(dir, "version.txt")) {
		return false
	}
	if hasServerExe(dir) {
		return true
	}
	return present(filepath.Join(dir, "mods")) && present(filepath.Join(dir, "ugc_mods"))
}

// manifestConfirms 用同库安装清单确认目录，兼容文件不完整但清单有效的安装
func manifestConfirms(dir, id string) bool {
	dir = filepath.Clean(dir)
	common := filepath.Dir(dir)
	apps := filepath.Dir(common)
	if !strings.EqualFold(filepath.Base(common), "common") || !strings.EqualFold(filepath.Base(apps), "steamapps") {
		return false
	}
	v, ok := manifestInfo(apps, id)
	return ok && strings.EqualFold(filepath.Clean(v.dir), dir)
}

func validCluster(dir string) bool {
	if dir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, "Master", "server_log.txt"))
	return err == nil && info.Mode().IsRegular()
}

func looksLikeDir(v string) bool { return strings.ContainsAny(v, `:\/`) }

func addLibrary(dst *[]string, seen map[string]bool, raw string) {
	v := strings.TrimSpace(raw)
	if v == "" || !looksLikeDir(v) {
		return
	}
	v = strings.ReplaceAll(v, `\\`, `\`)
	v = filepath.Clean(filepath.FromSlash(v))
	if !filepath.IsAbs(v) {
		return
	}
	key := strings.ToLower(v)
	if seen[key] {
		return
	}
	seen[key] = true
	*dst = append(*dst, v)
}

// expandLibraries 合并每个 Steam 根目录和 libraryfolders.vdf 中登记的库
func expandLibraries(roots []string) []string {
	var libs []string
	seen := map[string]bool{}
	for _, root := range roots {
		root = filepath.Clean(root)
		if !present(filepath.Join(root, "steamapps")) {
			continue
		}
		addLibrary(&libs, seen, root)
		src := metadata(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
		for _, m := range libraryRE.FindAllStringSubmatch(src, -1) {
			addLibrary(&libs, seen, m[1])
		}
	}
	return libs
}

func fixedDrives() []string {
	drives, _ := windows.GetLogicalDrives()
	var out []string
	for i := uint32(0); i < 26; i++ {
		if drives&(1<<i) == 0 {
			continue
		}
		dir := string(rune('A'+i)) + ":\\"
		ptr, _ := windows.UTF16PtrFromString(dir)
		if windows.GetDriveType(ptr) == windows.DRIVE_FIXED {
			out = append(out, dir)
		}
	}
	return out
}

func registryRoots() []string {
	var roots []string
	seen := map[string]bool{}
	add := func(raw string, isDir bool) {
		v := strings.TrimSpace(raw)
		if v == "" {
			return
		}
		v = filepath.Clean(filepath.FromSlash(v))
		if !isDir {
			v = filepath.Dir(v)
		}
		if !filepath.IsAbs(v) {
			return
		}
		key := strings.ToLower(v)
		if !seen[key] {
			seen[key] = true
			roots = append(roots, v)
		}
	}
	if key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		if v, _, e := key.GetStringValue("SteamPath"); e == nil {
			add(v, true)
		}
		if v, _, e := key.GetStringValue("SteamExe"); e == nil {
			add(v, false)
		}
		key.Close()
	}
	// 64 位系统上 32 位 Steam 的安装路径通常位于 WOW6432Node
	for _, path := range []string{`SOFTWARE\WOW6432Node\Valve\Steam`, `SOFTWARE\Valve\Steam`} {
		if key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE); err == nil {
			if v, _, e := key.GetStringValue("InstallPath"); e == nil {
				add(v, true)
			}
			key.Close()
		}
	}
	return roots
}

func defaultSteamRoots(drives []string) []string {
	var roots []string
	for _, drive := range drives {
		for _, rel := range []string{"Steam", "SteamLibrary", `Program Files (x86)\Steam`, `Program Files\Steam`, `Games\Steam`, `Games\SteamLibrary`} {
			root := filepath.Join(drive, rel)
			if present(filepath.Join(root, "steamapps")) {
				roots = append(roots, root)
			}
		}
	}
	return roots
}

func hasManifest(apps string) bool {
	return present(filepath.Join(apps, "appmanifest_322330.acf")) || present(filepath.Join(apps, "appmanifest_343050.acf"))
}

// scanDriveLibraries 只在注册表和默认位置找不全时兜底
// 仅检查固定磁盘顶层目录和常见容器目录，不做整盘递归，控制启动耗时
func scanDriveLibraries(roots []string) []string {
	var found []string
	seen := map[string]bool{}
	add := func(dir string) {
		apps := filepath.Join(dir, "steamapps")
		if !hasManifest(apps) &&
			!isGameDir(filepath.Join(apps, "common", "Don't Starve Together")) &&
			!isServerDir(filepath.Join(apps, "common", "Don't Starve Together Dedicated Server")) {
			return
		}
		addLibrary(&found, seen, dir)
	}
	for _, root := range roots {
		add(root)
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, item := range entries {
			if !item.IsDir() {
				continue
			}
			name := strings.ToLower(item.Name())
			if scanSkipped[name] {
				continue
			}
			dir := filepath.Join(root, item.Name())
			add(dir)
			if !steamContainers[name] {
				continue
			}
			children, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, child := range children {
				if child.IsDir() {
					add(filepath.Join(dir, child.Name()))
				}
			}
		}
	}
	return found
}

type panelInfo struct {
	cfg, server, ugc, cluster, root string
}

// readPanel 读取 dst-admin-go 配置里的路径字段，只接受实际存在的目录和有效存档
func readPanel(cfg, documents string) panelInfo {
	src := metadata(cfg)
	info := panelInfo{cfg: cfg, root: documents}
	if v := setting(src, "force_install_dir"); v != "" && present(v) {
		info.server = filepath.Clean(v)
	}
	if v := setting(src, "ugc_directory"); v != "" && present(v) {
		info.ugc = filepath.Clean(v)
	}
	if parent := setting(src, "persistent_storage_root"); parent != "" {
		conf := setting(src, "conf_dir")
		if conf == "" {
			conf = "DoNotStarveTogether"
		}
		if filepath.IsLocal(conf) {
			info.root = filepath.Join(parent, conf)
		}
	}
	if name := setting(src, "cluster"); name != "" && filepath.IsLocal(name) {
		dir := filepath.Join(info.root, name)
		if validCluster(dir) {
			info.cluster = dir
		}
	}
	return info
}

// latestCluster 在多个本地存档中选择地面日志最近写入的一个
func latestCluster(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	best := ""
	var bestTime time.Time
	for _, item := range entries {
		if !item.IsDir() {
			continue
		}
		dir := filepath.Join(root, item.Name())
		if !validCluster(dir) {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, "Master", "server_log.txt"))
		if err != nil {
			continue
		}
		if best == "" || info.ModTime().After(bestTime) || info.ModTime().Equal(bestTime) && dir < best {
			best, bestTime = dir, info.ModTime()
		}
	}
	return best
}

func Discover() Paths {
	doc, _ := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	p := Paths{Documents: filepath.Join(doc, "Klei", "DoNotStarveTogether")}
	clusterRoot := p.Documents
	drives := fixedDrives()

	var panels []panelInfo
	for _, drive := range drives {
		cfg := filepath.Join(drive, "dst-admin-go", "dst_config")
		if present(cfg) {
			panels = append(panels, readPanel(cfg, p.Documents))
		}
	}
	var panel *panelInfo
	for i := range panels {
		if panels[i].cluster != "" {
			panel = &panels[i]
			break
		}
	}
	if panel == nil && len(panels) > 0 {
		panel = &panels[0]
	}
	if panel != nil {
		p.Panel, p.Server, p.UGC, p.Cluster = panel.cfg, panel.server, panel.ugc, panel.cluster
		clusterRoot = panel.root
	}
	if p.Cluster == "" {
		p.Cluster = latestCluster(clusterRoot)
	}

	roots := registryRoots()
	roots = append(roots, defaultSteamRoots(drives)...)
	libs := expandLibraries(roots)
	if game := findInstall(libs, "322330"); game != "" {
		p.SetGame(game)
	}
	if p.Server == "" {
		p.Server = findInstall(libs, "343050")
	}
	if p.Game == "" || p.Server == "" {
		extra := scanDriveLibraries(drives)
		if len(extra) > 0 {
			libs = expandLibraries(append(roots, extra...))
			if p.Game == "" {
				if game := findInstall(libs, "322330"); game != "" {
					p.SetGame(game)
				}
			}
			if p.Server == "" {
				p.Server = findInstall(libs, "343050")
			}
		}
	}
	return p
}

// findSteamApps 从所在位置向上最多检查四层，兼容游戏目录、mods 和工坊缓存目录
func findSteamApps(path string) string {
	dir := filepath.Clean(path)
	for range 4 {
		if strings.EqualFold(filepath.Base(dir), "steamapps") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
	return ""
}

func (p *Paths) SetGame(game string) {
	if game == "" {
		p.Game, p.Workshop = "", ""
		return
	}
	p.Game = filepath.Clean(game)
	p.Workshop = ""
	if apps := findSteamApps(p.Game); apps != "" {
		p.Workshop = filepath.Join(apps, "workshop", "content", "322330")
	}
}

// ResolveGameDir 接受游戏目录、mods 目录、steamapps、Steam 库根目录或安装清单
func ResolveGameDir(input string) (string, error) {
	path := strings.TrimSpace(input)
	if path == "" {
		return "", errors.New("未选择游戏目录")
	}
	path = filepath.Clean(filepath.FromSlash(path))
	info, err := os.Stat(path)
	if err != nil {
		return "", errors.New("找不到所选位置，请确认文件夹存在")
	}
	if !info.IsDir() {
		if strings.EqualFold(filepath.Base(path), "appmanifest_322330.acf") {
			if v, ok := manifestInfo(filepath.Dir(path), "322330"); ok {
				return filepath.Clean(v.dir), nil
			}
			return "", errors.New("安装清单未指向有效的游戏目录")
		}
		return "", errGameFolder
	}
	if isGameDir(path) || manifestConfirms(path, "322330") {
		return path, nil
	}
	if isServerDir(path) || manifestConfirms(path, "343050") {
		return "", errors.New("这是专服目录，请选择客户端游戏文件夹 Don't Starve Together")
	}
	if strings.EqualFold(filepath.Base(path), "mods") {
		if parent := filepath.Dir(path); isGameDir(parent) || manifestConfirms(parent, "322330") {
			return parent, nil
		}
	}
	for _, apps := range []string{filepath.Join(path, "steamapps"), path} {
		if v, ok := manifestInfo(apps, "322330"); ok {
			return filepath.Clean(v.dir), nil
		}
		if dir := filepath.Join(apps, "common", "Don't Starve Together"); isGameDir(dir) {
			return dir, nil
		}
	}
	if strings.EqualFold(filepath.Base(path), "common") {
		apps := filepath.Dir(path)
		if v, ok := manifestInfo(apps, "322330"); ok {
			return filepath.Clean(v.dir), nil
		}
		if dir := filepath.Join(path, "Don't Starve Together"); isGameDir(dir) {
			return dir, nil
		}
	}
	if apps := findSteamApps(path); apps != "" {
		if v, ok := manifestInfo(apps, "322330"); ok {
			return filepath.Clean(v.dir), nil
		}
		if dir := filepath.Join(apps, "common", "Don't Starve Together"); isGameDir(dir) {
			return dir, nil
		}
	}
	return "", errGameFolder
}

// ResolveServerDir 接受专服目录、mods/ugc_mods 目录、steamapps、Steam 库根目录或安装清单
func ResolveServerDir(input string) (string, error) {
	path := strings.TrimSpace(input)
	if path == "" {
		return "", errors.New("未选择专服目录")
	}
	path = filepath.Clean(filepath.FromSlash(path))
	info, err := os.Stat(path)
	if err != nil {
		return "", errors.New("找不到所选位置，请确认文件夹存在")
	}
	if !info.IsDir() {
		if strings.EqualFold(filepath.Base(path), "appmanifest_343050.acf") {
			if v, ok := manifestInfo(filepath.Dir(path), "343050"); ok {
				return filepath.Clean(v.dir), nil
			}
			return "", errors.New("安装清单未指向有效的专服目录")
		}
		return "", errServerFolder
	}
	if isServerDir(path) || manifestConfirms(path, "343050") {
		return path, nil
	}
	if isGameDir(path) || manifestConfirms(path, "322330") {
		return "", errors.New("这是客户端游戏目录，请选择专服文件夹 Don't Starve Together Dedicated Server")
	}
	if base := strings.ToLower(filepath.Base(path)); base == "mods" || base == "ugc_mods" {
		if parent := filepath.Dir(path); isServerDir(parent) || manifestConfirms(parent, "343050") {
			return parent, nil
		}
	}
	for _, apps := range []string{filepath.Join(path, "steamapps"), path} {
		if v, ok := manifestInfo(apps, "343050"); ok {
			return filepath.Clean(v.dir), nil
		}
		if dir := filepath.Join(apps, "common", "Don't Starve Together Dedicated Server"); isServerDir(dir) {
			return dir, nil
		}
	}
	if strings.EqualFold(filepath.Base(path), "common") {
		apps := filepath.Dir(path)
		if v, ok := manifestInfo(apps, "343050"); ok {
			return filepath.Clean(v.dir), nil
		}
		if dir := filepath.Join(path, "Don't Starve Together Dedicated Server"); isServerDir(dir) {
			return dir, nil
		}
	}
	if apps := findSteamApps(path); apps != "" {
		if v, ok := manifestInfo(apps, "343050"); ok {
			return filepath.Clean(v.dir), nil
		}
		if dir := filepath.Join(apps, "common", "Don't Starve Together Dedicated Server"); isServerDir(dir) {
			return dir, nil
		}
	}
	return "", errServerFolder
}

// ResolveClusterDir 接受存档文件夹、cluster.ini、Master/Caves 子目录或只含一个存档的根目录
func ResolveClusterDir(input string) (string, error) {
	path := strings.TrimSpace(input)
	if path == "" {
		return "", errors.New("未选择存档文件夹")
	}
	path = filepath.Clean(filepath.FromSlash(path))
	info, err := os.Stat(path)
	if err != nil {
		return "", errors.New("找不到所选位置，请确认文件夹存在")
	}
	if !info.IsDir() {
		if strings.EqualFold(filepath.Base(path), "cluster.ini") {
			path = filepath.Dir(path)
		} else {
			return "", errClusterFolder
		}
	}
	if validCluster(path) {
		return path, nil
	}
	if base := filepath.Base(path); strings.EqualFold(base, "Master") || strings.EqualFold(base, "Caves") {
		if parent := filepath.Dir(path); validCluster(parent) {
			return parent, nil
		}
	}
	entries, err := os.ReadDir(path)
	if err == nil {
		var clusters []string
		for _, item := range entries {
			if item.IsDir() {
				dir := filepath.Join(path, item.Name())
				if validCluster(dir) {
					clusters = append(clusters, dir)
				}
			}
		}
		if len(clusters) == 1 {
			return clusters[0], nil
		}
		if len(clusters) > 1 {
			return "", errors.New("该目录包含多个存档，请选择具体存档文件夹")
		}
	}
	return "", errClusterFolder
}

func (p *Paths) UseGameDir(input string) error {
	game, err := ResolveGameDir(input)
	if err != nil {
		return err
	}
	p.SetGame(game)
	return nil
}

// UseServerDir 选中专服目录后清空旧 UGC 路径，扫描时回退到该专服自身的 ugc_mods
func (p *Paths) UseServerDir(input string) error {
	dir, err := ResolveServerDir(input)
	if err != nil {
		return err
	}
	p.Server = dir
	p.UGC = ""
	return nil
}

func (p *Paths) UseClusterDir(input string) error {
	dir, err := ResolveClusterDir(input)
	if err != nil {
		return err
	}
	p.Cluster = dir
	return nil
}

func (p *Paths) ChooseManifest(path string) bool {
	apps := filepath.Dir(path)
	switch strings.ToLower(filepath.Base(path)) {
	case "appmanifest_322330.acf":
		if v, ok := manifestInfo(apps, "322330"); ok {
			p.SetGame(v.dir)
			return true
		}
	case "appmanifest_343050.acf":
		if v, ok := manifestInfo(apps, "343050"); ok {
			p.Server = v.dir
			p.UGC = ""
			return true
		}
	}
	return false
}
