package main

import (
	"context"
	"fmt"
	"strings"

	"log"
	"os"

	"github.com/injoyai/tdx"
)

// getAllCode 读取 main_code.txt，支持「仅代码」或「代码\t股票简称」格式，返回 6 位代码列表
func getAllCode(ctx context.Context) ([]string, error) {
	var allCode []string
	data, err := os.ReadFile("data/code/main_code.txt")
	if err != nil {
		log.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}
		code := strings.TrimSpace(parts[0])
		if len(code) == 8 && (strings.HasPrefix(code, "sh") || strings.HasPrefix(code, "sz")) {
			code = code[2:]
		}
		if len(code) == 6 {
			allCode = append(allCode, code)
		}
	}
	return allCode, nil
}

//func getPriceDataByCodes(ctx context.Context, codes []string) (map[string]float64, error) {
//
//}

func main() {
	// 连接服务器，开启日志，支持断线重连
	c, err := tdx.Dial("124.71.187.122:7709", tdx.WithDebug(), tdx.WithRedial())
	if err != nil {
		panic(err)
	}

	ctx := context.Background()

	allCode, err := getAllCode(ctx)

	if err != nil {
		panic(err)
	}
	fmt.Println(allCode)

	//// 获取行情
	//resp, err := c.GetQuote("sz000001", "sh600008")
	//if err != nil {
	//	panic(err)
	//}
	//
	//for _, v := range resp {
	//	fmt.Printf("%#v\n", v)
	//}

	indexs, err := c.GetKlineDay("000001", 0, 10)
	if err != nil {
		panic(err)
	}
	for _, v := range indexs.List {
		fmt.Printf("%#v\n", v)
	}

	<-c.Done()
}
