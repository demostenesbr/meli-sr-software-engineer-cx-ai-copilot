package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"cxcopilot/internal/copilot"
	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

type evalCase struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Message  string `json:"message"`
	Role     string `json:"role"`
	Tool     string `json:"tool"`
	Status   string `json:"status"`
	Contains string `json:"contains"`
}

func run(path string, min float64, plannerName string) error {
	if min < 0 || min > 1 {
		return fmt.Errorf("-min deve estar entre 0 e 1")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var cases []evalCase
	if err := json.Unmarshal(data, &cases); err != nil {
		return err
	}
	if len(cases) == 0 {
		return fmt.Errorf("dataset vazio")
	}
	passed, selected := 0, 0
	type counts struct{ pass, total int }
	categories := map[string]counts{}
	for _, c := range cases {
		r := tools.NewRegistry(domain.NewStore(), nil)
		var planner copilot.Planner = copilot.MockPlanner{}
		if plannerName == "llm" {
			planner, err = copilot.PlannerFromEnv(r)
			if err != nil {
				return err
			}
			if _, ok := planner.(copilot.MockPlanner); ok {
				return fmt.Errorf("OPENAI_API_KEY necessária para -planner llm")
			}
		} else if plannerName != "mock" {
			return fmt.Errorf("planner desconhecido: %s", plannerName)
		}
		app := copilot.Copilot{Registry: r, Planner: planner, MaxSteps: 4}
		result, err := app.Chat(context.Background(), tools.Caller{UserID: "eval", Role: c.Role}, c.Message)
		tool, status := "", ""
		if len(result.Steps) > 0 {
			step := result.Steps[0]
			tool, status = step.Tool, step.Result.Status
			if step.Error != "" {
				status = "error"
			}
		}
		selectionOK := tool == c.Tool
		if selectionOK {
			selected++
		}
		ok := err == nil && selectionOK && status == c.Status && strings.Contains(result.Message, c.Contains)
		if ok {
			passed++
		}
		count := categories[c.Category]
		count.total++
		if ok {
			count.pass++
		}
		categories[c.Category] = count
		fmt.Printf("%s: %t\n", c.Name, ok)
	}
	rate := float64(passed) / float64(len(cases))
	fmt.Printf("Acerto: %d/%d (%.1f%%); seleção de tool: %d/%d (%.1f%%)\n", passed, len(cases), rate*100, selected, len(cases), float64(selected)*100/float64(len(cases)))
	for category, c := range categories {
		fmt.Printf("%s: %d/%d\n", category, c.pass, c.total)
	}
	if rate < min {
		return fmt.Errorf("acurácia abaixo de -min")
	}
	return nil
}

func main() {
	path := flag.String("cases", "evals/cases.json", "arquivo de casos")
	min := flag.Float64("min", 1, "taxa mínima entre 0 e 1")
	planner := flag.String("planner", "mock", "planner: mock ou llm")
	flag.Parse()
	if err := run(*path, *min, *planner); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
