// 股票价格维护：从 main_code 读取股票列表，拉取最近 180 个交易日日 K 线，写入 price/<code>.txt
// 建议在项目根目录执行：go run ./cmd/price_maintain
package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/injoyai/tdx"
	"github.com/injoyai/tdx/protocol"
)

const (
	mainCodePath   = "data/code/main_code.txt"
	priceDir       = "data/price"
	tradingDays    = 180 // 保持 180 个交易日的窗口
	fetchRecentNum = 40  // 已有数据时只拉取最近 N 个交易日用于增量
)

type priceRow struct {
	date   string
	open   float64
	high   float64
	low    float64
	close  float64
	volume int64
}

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

// readPriceFile 读取本地已有数据，文件不存在或为空返回 nil。
func readPriceFile(code string) ([]priceRow, error) {
	fpath := filepath.Join(priceDir, code+".txt")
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

// mergeAndTrim 合并已有与新增（同日期以新数据为准），按日期排序后保留最近 keep 条。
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

func writePriceRows(code string, rows []priceRow) error {
	if err := os.MkdirAll(priceDir, 0755); err != nil {
		return err
	}
	fpath := filepath.Join(priceDir, code+".txt")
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

func run(ctx context.Context) error {
	codes, err := loadMainCodes(mainCodePath)
	if err != nil {
		return fmt.Errorf("读取 %s: %w", mainCodePath, err)
	}
	log.Printf("共 %d 只股票，开始拉取日 K 线并写入 %s/", len(codes), priceDir)

	c, err := tdx.Dial("124.71.187.122:7709", tdx.WithRedial())
	if err != nil {
		return fmt.Errorf("连接 TDX: %w", err)
	}

	ok, fail := 0, 0
	for i, code := range codes {
		existing, err := readPriceFile(code)
		if err != nil {
			log.Printf("[%d/%d] %s 读本地: %v", i+1, len(codes), code, err)
			fail++
			continue
		}

		count := tradingDays
		if len(existing) > 0 {
			count = fetchRecentNum // 已有数据只拉最近一段
		}
		resp, err := c.GetKlineDay(code, 0, uint16(count))
		if err != nil {
			log.Printf("[%d/%d] %s GetKlineDay: %v", i+1, len(codes), code, err)
			fail++
			continue
		}
		if len(resp.List) == 0 {
			log.Printf("[%d/%d] %s 无数据", i+1, len(codes), code)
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
			log.Printf("[%d/%d] %s 写入: %v", i+1, len(codes), code, err)
			fail++
			continue
		}
		ok++
		if (i+1)%200 == 0 {
			log.Printf("已处理 %d/%d", i+1, len(codes))
		}
	}

	log.Printf("完成：成功 %d，失败 %d", ok, fail)
	c.Close()
	return nil
}

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
