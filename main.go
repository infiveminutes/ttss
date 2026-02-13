// 股票可视化 Web 程序 - 纯本地前后端一体化
// 运行方式：go run main.go
package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/injoyai/tdx"
	"github.com/injoyai/tdx/protocol"

	"infiveminutes/ttss/model"
)

// ==================== 可配置常量 ====================
const (
	// 股票数据目录（相对于项目根目录）
	StockDataDir = "data/price"
	// Web 服务端口
	ServerPort = "8080"
	// 价格保留小数位数
	PriceDecimalPlaces = 3
	// 静态资源目录
	StaticDir = "static"
)

// ==================== 数据结构 ====================
type StockData struct {
	Date   string  `json:"date"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume int64   `json:"volume"`
}

type StockResponse struct {
	Code string      `json:"code"`
	Data []StockData `json:"data"`
}

// ==================== 数据读取函数 ====================
// getStockFilePath 根据股票代码获取文件路径
func getStockFilePath(code string) string {
	return filepath.Join(StockDataDir, code+".txt")
}

// readStockTxt 读取股票 TXT 文件并解析为结构化数据
func readStockTxt(filePath string) ([]StockData, error) {
	// 检查文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil, fmt.Errorf("读取%s失败，文件不存在", filePath)
	}

	// 打开文件
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("读取%s失败，打开文件错误: %v", filePath, err)
	}
	defer file.Close()

	// 创建 CSV 读取器
	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("读取%s失败，CSV解析错误: %v", filePath, err)
	}

	// 检查数据是否为空
	if len(records) == 0 {
		return nil, fmt.Errorf("读取%s失败，文件为空", filePath)
	}

	// 校验表头
	if len(records) < 2 {
		return nil, fmt.Errorf("读取%s失败，数据行数不足（至少需要表头+1行数据）", filePath)
	}

	header := records[0]
	expectedHeader := []string{"date", "open", "high", "low", "close", "volume"}
	if len(header) != len(expectedHeader) {
		return nil, fmt.Errorf("读取%s失败，表头列数不匹配（期望%d列，实际%d列）", filePath, len(expectedHeader), len(header))
	}

	for i, col := range expectedHeader {
		if strings.ToLower(strings.TrimSpace(header[i])) != col {
			return nil, fmt.Errorf("读取%s失败，表头第%d列不匹配（期望%s，实际%s）", filePath, i+1, col, header[i])
		}
	}

	// 解析数据行
	var stockData []StockData
	for i, record := range records[1:] {
		if len(record) != 6 {
			log.Printf("警告：第%d行数据列数不正确，跳过", i+2)
			continue
		}

		// 解析日期（字符串）
		date := strings.TrimSpace(record[0])
		if date == "" {
			log.Printf("警告：第%d行日期为空，跳过", i+2)
			continue
		}

		// 解析价格（浮点数）
		open, err := strconv.ParseFloat(strings.TrimSpace(record[1]), 64)
		if err != nil {
			log.Printf("警告：第%d行开盘价格式错误（%s），跳过: %v", i+2, record[1], err)
			continue
		}

		high, err := strconv.ParseFloat(strings.TrimSpace(record[2]), 64)
		if err != nil {
			log.Printf("警告：第%d行最高价格式错误（%s），跳过: %v", i+2, record[2], err)
			continue
		}

		low, err := strconv.ParseFloat(strings.TrimSpace(record[3]), 64)
		if err != nil {
			log.Printf("警告：第%d行最低价格式错误（%s），跳过: %v", i+2, record[3], err)
			continue
		}

		close, err := strconv.ParseFloat(strings.TrimSpace(record[4]), 64)
		if err != nil {
			log.Printf("警告：第%d行收盘价格式错误（%s），跳过: %v", i+2, record[4], err)
			continue
		}

		// 解析成交量（整数）
		volume, err := strconv.ParseInt(strings.TrimSpace(record[5]), 10, 64)
		if err != nil {
			log.Printf("警告：第%d行成交量格式错误（%s），跳过: %v", i+2, record[5], err)
			continue
		}

		stockData = append(stockData, StockData{
			Date:   date,
			Open:   open,
			High:   high,
			Low:    low,
			Close:  close,
			Volume: volume,
		})
	}

	if len(stockData) == 0 {
		return nil, fmt.Errorf("读取%s失败，没有有效的数据行", filePath)
	}

	return stockData, nil
}

// ==================== HTTP 处理器 ====================
// stockDataHandler 处理 /api/stock 接口请求
func stockDataHandler(w http.ResponseWriter, r *http.Request) {
	// 设置响应头
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	// 获取股票代码参数
	code := r.URL.Query().Get("code")
	if code == "" {
		code = "000001" // 默认股票代码
	}

	// 移除可能的 sh/sz 前缀
	code = strings.TrimPrefix(strings.TrimPrefix(code, "sh"), "sz")
	code = strings.TrimPrefix(code, "SH")
	code = strings.TrimPrefix(code, "SZ")

	// 验证股票代码格式（6位数字）
	if len(code) != 6 {
		http.Error(w, fmt.Sprintf(`{"error":"股票代码格式错误，应为6位数字"}`, code), http.StatusBadRequest)
		return
	}

	// 构建文件路径
	filePath := getStockFilePath(code)

	// 读取股票数据
	data, err := readStockTxt(filePath)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusNotFound)
		return
	}

	// 构建响应
	response := StockResponse{
		Code: code,
		Data: data,
	}

	// 返回 JSON
	jsonData, err := json.Marshal(response)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"JSON编码失败: %v"}`, err), http.StatusInternalServerError)
		return
	}

	w.Write(jsonData)
}

// stockListHandler 处理 /api/stocks 接口，返回可用的股票代码列表及代码->简称映射
func stockListHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	// 读取股票数据目录
	files, err := os.ReadDir(StockDataDir)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"读取股票目录失败: %v"}`, err), http.StatusInternalServerError)
		return
	}

	var codes []string
	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".txt") {
			code := strings.TrimSuffix(file.Name(), ".txt")
			if len(code) == 6 {
				codes = append(codes, code)
			}
		}
	}

	// 从 main_code.txt 读取代码->简称，供前端展示
	names, _ := loadStockNames(mainCodePath)
	if names == nil {
		names = make(map[string]string)
	}

	response := map[string]interface{}{
		"codes": codes,
		"names": names,
		"count": len(codes),
	}

	jsonData, err := json.Marshal(response)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"JSON编码失败: %v"}`, err), http.StatusInternalServerError)
		return
	}

	w.Write(jsonData)
}

// ==================== 价格刷新功能 ====================
type priceRow struct {
	date   string
	open   float64
	high   float64
	low    float64
	close  float64
	volume int64
}

const (
	mainCodePath   = "data/code/main_code.txt"
	tradingDays    = 180 // 保持 180 个交易日的窗口
	fetchRecentNum = 40  // 已有数据时只拉取最近 N 个交易日用于增量
)

// loadMainCodes 读取股票代码列表
// 支持两种格式：1）仅股票代码；2）代码\t股票简称（取第一列作为代码）
func loadMainCodes(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var codes []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		// 支持「代码\t简称」：取第一个字段
		first := strings.Fields(line)
		if len(first) == 0 {
			continue
		}
		code := strings.TrimSpace(first[0])
		if len(code) == 8 && (strings.HasPrefix(code, "sh") || strings.HasPrefix(code, "sz")) {
			code = code[2:]
		}
		if len(code) == 6 {
			codes = append(codes, code)
		}
	}
	return codes, sc.Err()
}

// loadStockNames 读取 main_code.txt，返回 代码 -> 股票简称 映射（仅包含「代码\t简称」格式的行）
func loadStockNames(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	names := make(map[string]string)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		code := strings.TrimSpace(parts[0])
		if len(code) == 8 && (strings.HasPrefix(code, "sh") || strings.HasPrefix(code, "sz")) {
			code = code[2:]
		}
		if len(code) != 6 {
			continue
		}
		if len(parts) == 2 {
			names[code] = strings.TrimSpace(parts[1])
		}
	}
	return names, sc.Err()
}

// readPriceFile 读取本地已有数据
func readPriceFile(code string) ([]priceRow, error) {
	fpath := filepath.Join(StockDataDir, code+".txt")
	f, err := os.Open(fpath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	var rows []priceRow
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "date,") {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) != 6 {
			continue
		}
		open, _ := strconv.ParseFloat(parts[1], 64)
		high, _ := strconv.ParseFloat(parts[2], 64)
		low, _ := strconv.ParseFloat(parts[3], 64)
		close_, _ := strconv.ParseFloat(parts[4], 64)
		vol, _ := strconv.ParseInt(parts[5], 10, 64)
		rows = append(rows, priceRow{date: parts[0], open: open, high: high, low: low, close: close_, volume: vol})
	}
	return rows, sc.Err()
}

// klinesToRows 转换 K 线数据
func klinesToRows(list []*protocol.Kline) []priceRow {
	rows := make([]priceRow, len(list))
	for i, k := range list {
		rows[i] = priceRow{
			date:   k.Time.Format("2006-01-02"),
			open:   k.Open.Float64(),
			high:   k.High.Float64(),
			low:    k.Low.Float64(),
			close:  k.Close.Float64(),
			volume: k.Volume,
		}
	}
	return rows
}

// mergeAndTrim 合并已有与新增数据
func mergeAndTrim(existing, newRows []priceRow, keep int) []priceRow {
	m := make(map[string]priceRow)
	for _, r := range existing {
		m[r.date] = r
	}
	for _, r := range newRows {
		m[r.date] = r
	}
	var out []priceRow
	for _, r := range m {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].date < out[j].date })
	if len(out) <= keep {
		return out
	}
	return out[len(out)-keep:]
}

// writePriceRows 写入价格数据
func writePriceRows(code string, rows []priceRow) error {
	if err := os.MkdirAll(StockDataDir, 0755); err != nil {
		return err
	}
	fpath := filepath.Join(StockDataDir, code+".txt")
	f, err := os.Create(fpath)
	if err != nil {
		return err
	}
	defer f.Close()
	bw := bufio.NewWriter(f)
	if _, err := bw.WriteString("date,open,high,low,close,volume\n"); err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := fmt.Fprintf(bw, "%s,%.3f,%.3f,%.3f,%.3f,%d\n",
			r.date, r.open, r.high, r.low, r.close, r.volume); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// refreshPrices 刷新所有股票价格数据
func refreshPrices(ctx context.Context) (map[string]interface{}, error) {
	codes, err := loadMainCodes(mainCodePath)
	if err != nil {
		return nil, fmt.Errorf("读取 %s: %w", mainCodePath, err)
	}

	c, err := tdx.Dial("124.71.187.122:7709", tdx.WithRedial())
	if err != nil {
		return nil, fmt.Errorf("连接 TDX: %w", err)
	}
	defer c.Close()

	ok, fail := 0, 0
	var errors []string

	for _, code := range codes {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("刷新被取消")
		default:
		}

		existing, err := readPriceFile(code)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: 读本地失败 %v", code, err))
			fail++
			continue
		}

		count := tradingDays
		if len(existing) > 0 {
			count = fetchRecentNum
		}

		resp, err := c.GetKlineDay(code, 0, uint16(count))
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: 获取数据失败 %v", code, err))
			fail++
			continue
		}

		if len(resp.List) == 0 {
			errors = append(errors, fmt.Sprintf("%s: 无数据", code))
			fail++
			continue
		}

		var toWrite []priceRow
		if len(existing) == 0 {
			toWrite = klinesToRows(resp.List)
			sort.Slice(toWrite, func(a, b int) bool { return toWrite[a].date < toWrite[b].date })
		} else {
			newRows := klinesToRows(resp.List)
			toWrite = mergeAndTrim(existing, newRows, tradingDays)
		}

		if err := writePriceRows(code, toWrite); err != nil {
			errors = append(errors, fmt.Sprintf("%s: 写入失败 %v", code, err))
			fail++
			continue
		}

		ok++
	}

	result := map[string]interface{}{
		"success": true,
		"total":   len(codes),
		"ok":      ok,
		"fail":    fail,
		"errors":  errors[:min(10, len(errors))], // 只返回前10个错误
	}

	return result, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// refreshHandler 处理价格刷新请求
func refreshHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"只支持 POST 请求"}`, http.StatusMethodNotAllowed)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	result, err := refreshPrices(ctx)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	jsonData, err := json.Marshal(result)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"JSON编码失败: %v"}`, err), http.StatusInternalServerError)
		return
	}

	w.Write(jsonData)
}

// ==================== 选股功能 ====================
// parseScreenerOptions 从请求中解析选股参数，未传或非法时使用默认值
func parseScreenerOptions(r *http.Request) *model.ScreenerOptions {
	opts := &model.ScreenerOptions{
		SearchWindow:       60,
		BuyPointWithinDays: 3,
	}
	if v := r.URL.Query().Get("window"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			opts.SearchWindow = n
		}
	}
	if v := r.URL.Query().Get("buy_point_days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			opts.BuyPointWithinDays = n
		}
	}
	return opts
}

// screenHandler 处理选股请求
// GET /api/screen?code=000001 或 GET /api/screen (扫描所有股票)
// 可选参数：window=60（扫描窗口天数）, buy_point_days=3（只返回最近 N 天内的买点）
func screenHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	code := r.URL.Query().Get("code")
	opts := parseScreenerOptions(r)

	var results []model.StockAnalysis

	if code != "" {
		// 单个股票分析
		code = strings.TrimPrefix(strings.TrimPrefix(code, "sh"), "sz")
		code = strings.TrimPrefix(code, "SH")
		code = strings.TrimPrefix(code, "SZ")

		if len(code) != 6 {
			http.Error(w, fmt.Sprintf(`{"error":"股票代码格式错误，应为6位数字"}`, code), http.StatusBadRequest)
			return
		}

		filePath := getStockFilePath(code)
		data, err := readStockTxt(filePath)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusNotFound)
			return
		}

		// 转换为model.StockData
		modelData := make([]model.StockData, len(data))
		for i, d := range data {
			modelData[i] = model.StockData{
				Date:   d.Date,
				Open:   d.Open,
				High:   d.High,
				Low:    d.Low,
				Close:  d.Close,
				Volume: d.Volume,
			}
		}

		analysis := model.AnalyzeStock(code, modelData, opts)
		results = append(results, analysis)
	} else {
		// 扫描所有股票
		files, err := os.ReadDir(StockDataDir)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"读取股票目录失败: %v"}`, err), http.StatusInternalServerError)
			return
		}

		for _, file := range files {
			if !file.IsDir() && strings.HasSuffix(file.Name(), ".txt") {
				stockCode := strings.TrimSuffix(file.Name(), ".txt")
				if len(stockCode) != 6 {
					continue
				}

				filePath := getStockFilePath(stockCode)
				data, err := readStockTxt(filePath)
				if err != nil {
					continue // 跳过读取失败的股票
				}

				// 转换为model.StockData
				modelData := make([]model.StockData, len(data))
				for i, d := range data {
					modelData[i] = model.StockData{
						Date:   d.Date,
						Open:   d.Open,
						High:   d.High,
						Low:    d.Low,
						Close:  d.Close,
						Volume: d.Volume,
					}
				}

				analysis := model.AnalyzeStock(stockCode, modelData, opts)
				if analysis.HasPattern {
					results = append(results, analysis)
				}
			}
		}
	}

	response := map[string]interface{}{
		"success": true,
		"count":   len(results),
		"results": results,
	}

	jsonData, err := json.Marshal(response)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"JSON编码失败: %v"}`, err), http.StatusInternalServerError)
		return
	}

	w.Write(jsonData)
}

// ==================== 静态资源检查 ====================
// checkStaticFiles 检查静态资源文件是否存在
func checkStaticFiles() error {
	// 检查静态资源目录
	if _, err := os.Stat(StaticDir); os.IsNotExist(err) {
		return fmt.Errorf("静态资源目录不存在: %s，请确保 static/ 目录存在", StaticDir)
	}

	// 检查 HTML 文件
	htmlPath := filepath.Join(StaticDir, "html", "index.html")
	if _, err := os.Stat(htmlPath); os.IsNotExist(err) {
		return fmt.Errorf("HTML文件不存在: %s", htmlPath)
	}

	// 检查 CSS 文件
	cssPath := filepath.Join(StaticDir, "css", "style.css")
	if _, err := os.Stat(cssPath); os.IsNotExist(err) {
		return fmt.Errorf("CSS文件不存在: %s", cssPath)
	}

	// 检查 JS 文件
	jsPath := filepath.Join(StaticDir, "js", "chart.js")
	if _, err := os.Stat(jsPath); os.IsNotExist(err) {
		return fmt.Errorf("JS文件不存在: %s", jsPath)
	}

	// 检查并自动下载 ECharts 文件（如果不存在）
	echartsPath := filepath.Join(StaticDir, "js", "echarts.min.js")
	if _, err := os.Stat(echartsPath); os.IsNotExist(err) {
		log.Printf("📥 ECharts核心文件不存在，正在自动下载...")
		if err := downloadECharts(echartsPath); err != nil {
			log.Printf("⚠️  自动下载ECharts失败: %v", err)
			log.Printf("   请手动从以下地址下载并保存到: %s", echartsPath)
			log.Printf("   下载地址: https://cdn.jsdelivr.net/npm/echarts@5/dist/echarts.min.js")
			log.Printf("   下载后程序即可纯离线运行")
			return fmt.Errorf("ECharts文件不存在且下载失败")
		} else {
			log.Printf("✅ ECharts核心文件下载成功: %s", echartsPath)
		}
	}

	return nil
}

// downloadECharts 自动下载 ECharts 核心文件
func downloadECharts(filePath string) error {
	url := "https://cdn.jsdelivr.net/npm/echarts@5/dist/echarts.min.js"

	// 创建 HTTP 请求
	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("下载请求失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败，HTTP状态码: %d", resp.StatusCode)
	}

	// 创建文件
	file, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("创建文件失败: %v", err)
	}
	defer file.Close()

	// 复制数据
	_, err = io.Copy(file, resp.Body)
	if err != nil {
		return fmt.Errorf("写入文件失败: %v", err)
	}

	return nil
}

// ==================== 主函数 ====================
func main() {
	// 检查静态资源文件
	if err := checkStaticFiles(); err != nil {
		log.Fatalf("❌ 静态资源检查失败: %v", err)
	}

	// 静态资源服务（处理 /static/ 路径，必须在根路径之前注册）
	// StripPrefix 去掉 /static/ 前缀后，在 static 目录下查找文件
	fs := http.FileServer(http.Dir(StaticDir))
	http.Handle("/static/", http.StripPrefix("/static/", fs))

	// API 路由
	http.HandleFunc("/api/stock", stockDataHandler)
	http.HandleFunc("/api/stocks", stockListHandler)
	http.HandleFunc("/api/refresh", refreshHandler)
	http.HandleFunc("/api/screen", screenHandler)

	// 根路径返回 HTML 页面（最后注册，作为默认处理器）
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.ServeFile(w, r, filepath.Join(StaticDir, "html", "index.html"))
		} else {
			// 其他路径返回 404
			http.NotFound(w, r)
		}
	})

	// 启动服务器
	addr := "127.0.0.1:" + ServerPort
	log.Printf("✅ 服务启动成功，纯本地访问地址：http://%s", addr)
	log.Printf("📁 前端静态资源目录：项目根目录/%s/", StaticDir)
	log.Printf("💡 提示：在浏览器中打开上述地址即可查看股票 K 线图 + 成交量图")
	log.Printf("💡 支持切换 price/ 目录下的所有股票代码")

	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("❌ 服务启动失败: %v", err)
	}
}
