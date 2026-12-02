package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func cmdConfig(args []string) int {
	fs := newFlagSet("config")
	provider := fs.String("provider", "", "切换供应商预设：deepseek|openai|zhipu|moonshot|qwen|ollama|lmstudio")
	model := fs.String("model", "", "模型名")
	baseURL := fs.String("base-url", "", "OpenAI 兼容 API 地址")
	setKey := fs.String("set-key", "", "保存 API key 到 ~/.codewiki/credentials.json")
	concurrency := fs.Int("concurrency", 0, "并发请求数")
	maxTokens := fs.Int("max-tokens", 0, "单次响应上限")
	language := fs.String("language", "", "文档语言：zh 或 en")
	test := fs.Bool("test", false, "发送一次最小请求验证配置")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg := loadLLMConfig()
	changed := false

	if *provider != "" {
		p := strings.ToLower(*provider)
		preset, ok := providerPresets[p]
		if !ok {
			fmt.Fprintf(os.Stderr, "未知供应商: %s\n可选：", *provider)
			var names []string
			for k := range providerPresets {
				names = append(names, k)
			}
			fmt.Fprintln(os.Stderr, strings.Join(names, ", "))
			return 2
		}
		cfg.Provider = p

		if *baseURL == "" {
			cfg.BaseURL = preset.baseURL
		}
		if *model == "" {
			cfg.Model = preset.model
		}
		changed = true
	}
	if *model != "" {
		cfg.Model = *model
		changed = true
	}
	if *baseURL != "" {
		cfg.BaseURL = strings.TrimSuffix(*baseURL, "/")
		changed = true
	}
	if *concurrency > 0 {
		cfg.Concurrency = *concurrency
		changed = true
	}
	if *maxTokens > 0 {
		cfg.MaxTokens = *maxTokens
		changed = true
	}
	if *language != "" {
		if *language != "zh" && *language != "en" {
			fmt.Fprintln(os.Stderr, "language 只支持 zh 或 en")
			return 2
		}
		cfg.Language = *language
		changed = true
	}
	if *setKey != "" {
		if err := saveAPIKey(cfg.Provider, *setKey); err != nil {
			fmt.Fprintf(os.Stderr, "保存密钥失败: %v\n", err)
			return 1
		}
		fmt.Printf("密钥已保存到 %s（供 %s 使用）\n", credsPath(), cfg.Provider)
	}

	if changed {
		if err := saveLLMConfig(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "保存配置失败: %v\n", err)
			return 1
		}
	}

	key := resolveAPIKey(cfg.Provider)

	if *test {
		if key == "" {
			fmt.Fprintln(os.Stderr, "未配置 API key，无法测试。")
			return 1
		}
		fmt.Printf("正在测试 %s @ %s …\n", cfg.Model, cfg.BaseURL)
		client := newLLMClient(cfg, key)
		if err := client.Ping(); err != nil {
			fmt.Fprintf(os.Stderr, "测试失败: %v\n", err)
			return 1
		}
		fmt.Println("✅ 连接正常，模型可用。")
	}

	if *asJSON {
		out := map[string]any{
			"provider":    cfg.Provider,
			"base_url":    cfg.BaseURL,
			"model":       cfg.Model,
			"concurrency": cfg.Concurrency,
			"max_tokens":  cfg.MaxTokens,
			"language":    cfg.Language,
			"api_key":     maskKey(key),
			"config_file": llmConfigPath(),
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
		return 0
	}

	if !changed && *setKey == "" && !*test {
		fmt.Println("当前 LLM 配置：")
		fmt.Printf("  供应商     %s\n", cfg.Provider)
		fmt.Printf("  API 地址   %s\n", cfg.BaseURL)
		fmt.Printf("  模型       %s\n", cfg.Model)
		fmt.Printf("  并发       %d\n", cfg.Concurrency)
		fmt.Printf("  响应上限   %d tokens\n", cfg.MaxTokens)
		fmt.Printf("  文档语言   %s\n", cfg.Language)
		fmt.Printf("  API key    %s\n", maskKey(key))
		fmt.Printf("  配置文件   %s\n", llmConfigPath())
		if key == "" {
			fmt.Println("\n还未配置密钥。运行：codewiki config -set-key <your-key>")
			fmt.Println("或设置环境变量 CODEWIKI_API_KEY。")
		} else {
			fmt.Println("\n验证连接：codewiki config -test")
		}
	}
	return 0
}

func maskKey(k string) string {
	if k == "" {
		return "（未配置）"
	}
	if len(k) <= 8 {
		return strings.Repeat("*", len(k))
	}
	return k[:4] + strings.Repeat("*", 8) + k[len(k)-4:]
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
