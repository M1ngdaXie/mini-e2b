package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/M1ngdaXie/mini-e2b/internal/client"
)

const (
	E2B_URL string = "http://127.0.0.1:9999"
)

func main() {
	url := flag.String("url", E2B_URL, "e2b sandbox url")
	flag.Parse() //parse ususally collects after flag is set
	args := flag.Args()
	if len(args) == 0 {
		fmt.Println("choose the subcmd : create | ls | rm")
		os.Exit(1)
	}
	client := client.New(*url)
	switch args[0] {
	case "create":
		createCmd := flag.NewFlagSet("create", flag.ExitOnError)
		ttl := createCmd.Int("ttl", 0, "seconds before the VM is auto-deleted (0 = server default)")
		createCmd.Parse(args[1:])
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		id, err := client.Create(ctx, *ttl)
		if err != nil {
			fatalf("create sandbox : %v", err)
		}
		fmt.Println(id)
	case "ls":
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		sandboxs, err := client.List(ctx)
		if err != nil {
			fatalf("listing sandbox : %v\n", err)
		}
		if len(sandboxs) == 0 {
			fmt.Println("No sandboxes found.")
			return
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tIP\tSTATE\tEXPIRES IN\t")
		for _, sb := range sandboxs {
			fmt.Fprintf(w, "%s\t%s\t%s\t%v\t\n", sb.Id, sb.IP, sb.State, time.Until(sb.ExpireTime).Round(time.Second))
		}
		w.Flush()
	case "rm":
		delCmd := flag.NewFlagSet("rm", flag.ExitOnError)
		all := delCmd.Bool("all", false, "delete all sandboxes")
		delCmd.Parse(args[1:])
		if *all {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			sandboxs, err := client.List(ctx)
			if err != nil {
				fatalf("listing sandbox : %v\n", err)
			}
			if len(sandboxs) == 0 {
				fmt.Println("No sandboxes to delete.")
				return
			}
			failed := false
			for _, sbx := range sandboxs {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				err := client.Delete(ctx, sbx.Id)
				if err != nil {
					fmt.Fprintf(os.Stderr, "resolve %q: %v\n", sbx.Id, err)
					failed = true
					continue
				}
				fmt.Println(sbx.Id)
			}
			if failed {
				os.Exit(1)
			}
		} else {
			ids := delCmd.Args()
			if len(ids) == 0 {
				fatalf("请指定要删除的 ID，或用 --all 删除全部")
			}
			failed := false
			for _, id := range ids {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				full, err := client.Resolve(ctx, id)
				if err != nil {
					fmt.Fprintf(os.Stderr, "e2bctl: resolve %q: %v\n", id, err)
					failed = true
					continue
				}
				if err := client.Delete(ctx, full); err != nil {
					fmt.Fprintf(os.Stderr, "delete %s: %v\n", full, err)
					failed = true
					continue
				}
				fmt.Println(full)
			}
			if failed {
				os.Exit(1)
			}
		}

	default:
		fatalf("未知子命令: %s\n", args[0])
	}
}

func fatalf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "e2bctl: "+format+"\n", a...)
	os.Exit(1)
}
