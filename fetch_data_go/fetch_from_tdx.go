package main

import (
	"context"
	"fmt"
	"strings"

	"log"
	"os"

	"github.com/injoyai/tdx"
)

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
		allCode = append(allCode, line)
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
