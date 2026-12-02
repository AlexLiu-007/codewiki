package main

import "fmt"

func cmdGenerate(args []string) int {
	fs := newFlagSet("generate")
	root := fs.String("root", ".", "仓库根目录")
	out := fs.String("out", "", "文档输出目录，默认 .codewiki/docs")
	force := fs.Bool("force", false, "覆盖已存在的文档（默认跳过人工内容）")
	doEnrich := fs.Bool("enrich", false, "生成后用 LLM 补全 TODO（需先配置 API key）")
	doVerify := fs.Bool("verify", true, "生成后校验出处")
	only := fs.String("only", "", "配合 -enrich：只处理指定文档")
	dryRun := fs.Bool("dry-run", false, "配合 -enrich：只预估开销，不调模型")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	total := 2
	if *doEnrich {
		total = 3
	}

	fmt.Printf("▶ 1/%d 抽取代码事实\n", total)
	if rc := cmdScan([]string{"-root=" + *root}); rc != 0 {
		return rc
	}

	fmt.Printf("\n▶ 2/%d 生成文档骨架\n", total)
	outlineArgs := []string{"-root=" + *root}
	if *out != "" {
		outlineArgs = append(outlineArgs, "-out="+*out)
	}
	if *force {
		outlineArgs = append(outlineArgs, "-force")
	}
	if rc := cmdOutline(outlineArgs); rc != 0 {
		return rc
	}

	if *doEnrich {
		fmt.Printf("\n▶ 3/%d 用 LLM 补全 TODO\n", total)
		enrichArgs := []string{"-root=" + *root}
		if *out != "" {
			enrichArgs = append(enrichArgs, "-docs="+*out)
		}
		if *only != "" {
			enrichArgs = append(enrichArgs, "-only="+*only)
		}
		if *dryRun {
			enrichArgs = append(enrichArgs, "-dry-run")
		}
		if rc := cmdEnrich(enrichArgs); rc != 0 {
			return rc
		}
	}

	if *doVerify {
		fmt.Println("\n▶ 校验出处")
		verifyArgs := []string{"-root=" + *root}
		if *out != "" {
			verifyArgs = append(verifyArgs, "-docs="+*out)
		}

		cmdVerify(verifyArgs)
	}

	fmt.Println("\n完成。下一步：")
	fmt.Println("  codewiki serve -root " + *root + "     # 浏览器里看效果")
	if !*doEnrich {
		fmt.Println("  codewiki enrich -root " + *root + "    # 用 LLM 补全剩余 TODO")
	}
	return 0
}
