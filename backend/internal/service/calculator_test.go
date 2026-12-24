package service

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"fgo-calc-backend/internal/repository"
)

func TestGetCombinationAllowsEmptyCombination(t *testing.T) {
	service := &CalculatorService{}

	combinations := service.GetCombination(0, nil, nil, "CN")
	if len(combinations) != 1 || len(combinations[0]) != 0 {
		t.Fatalf("expected one empty combination, got %#v", combinations)
	}
}

func TestGetCombinationRejectsIncludedCEAtZeroLimit(t *testing.T) {
	service := &CalculatorService{}

	combinations := service.GetCombination(0, []int{1}, nil, "CN")
	if len(combinations) != 0 {
		t.Fatalf("expected no combinations, got %#v", combinations)
	}
}

func TestOptimizePrefersLowerCostFormWhenBondIsEqual(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, "names"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"servants.json": `[{
			"id": 800100,
			"name": "Mash",
			"diff": {
				"default": {"name":"Default", "traits":[], "cost":0, "img":""},
				"expensive": {"name":"Expensive", "traits":[], "cost":16, "img":""}
			},
			"event_bonuses": {},
			"event_extra_bonuses": {}
		}]`,
		"ces.json":          `[]`,
		"names/traits.json": `{}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dataDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	repo, err := repository.NewRepository(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	service := NewCalculatorService(repo)

	teams, _ := service.Optimize(16, 1, 0, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "CN", false, nil, nil, nil, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected a team")
	}
	if teams[0].TotalCost != 0 || teams[0].DiffChoice[0] != "default" {
		t.Fatalf("expected the zero-cost form, got cost=%d diff=%q", teams[0].TotalCost, teams[0].DiffChoice[0])
	}
}

func TestFilterServantsUsesRegionalOverridesAndAvailability(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, "names"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"servants.json": `[
			{"id":1,"name":"regional","diff":{"default":{"name":"Default","traits":[2780],"cost":1,"img":"jp"}},"event_bonuses":{},"event_extra_bonuses":{}},
			{"id":2,"name":"jp-only","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":"jp"}},"event_bonuses":{},"event_extra_bonuses":{}}
		]`,
		"cn.json": `[
			{"id":1,"name":"regional-cn","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":"cn"}},"event_bonuses":{},"event_extra_bonuses":{}}
		]`,
		"cn_unavailable.txt": "2\n",
		"ces.json":           `[]`,
		"names/traits.json":  `{}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dataDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	repo, err := repository.NewRepository(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	service := NewCalculatorService(repo)

	jp := service.FilterServants(nil, nil, nil, "JP")
	cn := service.FilterServants(nil, nil, nil, "CN")
	if len(jp) != 2 || len(cn) != 1 || cn[0].Name != "regional-cn" {
		t.Fatalf("unexpected regional pools: JP=%#v CN=%#v", jp, cn)
	}
	if got := service.FilterServants([]int{2780}, nil, nil, "JP"); len(got) != 1 {
		t.Fatalf("expected JP trait match, got %#v", got)
	}
	if got := service.FilterServants([]int{2780}, nil, nil, "CN"); len(got) != 0 {
		t.Fatalf("expected no CN trait match, got %#v", got)
	}
	teams, _ := service.Optimize(1, 1, 0, 0, nil, nil, nil, []int{2}, []string{"default"}, nil, nil, nil, 100, "CN", false, nil, nil, nil, 0, nil)
	if len(teams) != 0 {
		t.Fatalf("expected unavailable mandatory servant to produce no teams, got %#v", teams)
	}
}

func TestOptimizeRequiredServantOverridesExclusionAndCanStandAlone(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, "names"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"servants.json": `[
			{"id":1,"name":"required","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
			{"id":2,"name":"unaffordable","diff":{"default":{"name":"Default","traits":[],"cost":16,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}}
		]`,
		"ces.json":          `[]`,
		"names/traits.json": `{}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dataDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	repo, err := repository.NewRepository(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	service := NewCalculatorService(repo)

	teams, _ := service.Optimize(1, 2, 0, 0, nil, nil, nil, []int{1}, []string{"default"}, []int{1}, nil, nil, 100, "CN", false, nil, nil, nil, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected the required-only team")
	}
	if len(teams[0].Servants) != 1 || teams[0].Servants[0] != 1 {
		t.Fatalf("expected only required servant 1, got %#v", teams[0].Servants)
	}
}

func TestOptimizeSearchesCECountsBelowCostHeuristic(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, "names"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"servants.json": `[{
			"id":1,"name":"servant","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},
			"event_bonuses":{},"event_extra_bonuses":{}
		}]`,
		"ces.json":          `[]`,
		"names/traits.json": `{}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dataDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	repo, err := repository.NewRepository(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	service := NewCalculatorService(repo)

	teams, _ := service.Optimize(128, 5, 6, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "CN", false, nil, nil, nil, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected a valid team with fewer than the heuristic CE count")
	}
}

func TestOptimizeAppliesPartyEventBonusOnlyWhenProviderIsSelected(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, "names"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"servants.json": `[
			{"id":1,"name":"provider","diff":{"default":{"name":"Default","traits":[],"cost":2,"img":""},"cheap":{"name":"Cheap","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_party_bonuses":{"CN":[{"id":100,"name":"event","bonus":5}]},"event_extra_bonuses":{}},
			{"id":2,"name":"ordinary-a","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_party_bonuses":{},"event_extra_bonuses":{}},
			{"id":3,"name":"ordinary-b","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_party_bonuses":{},"event_extra_bonuses":{}}
		]`,
		"ces.json":          `[]`,
		"names/traits.json": `{}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dataDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	repo, err := repository.NewRepository(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	service := NewCalculatorService(repo)

	withProvider, _ := service.Optimize(2, 2, 0, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "CN", true, []int{100}, nil, nil, 0, nil)
	if len(withProvider) == 0 || withProvider[0].TotalBond != 210 {
		t.Fatalf("expected selected provider to grant 5%% to both servants, got %#v", withProvider)
	}
	providerSelected := false
	for _, id := range withProvider[0].Servants {
		if id == 1 {
			providerSelected = true
		}
	}
	if !providerSelected {
		t.Fatalf("expected the provider in the optimal team, got %#v", withProvider[0].Servants)
	}
	if withProvider[0].TotalCost != 2 || withProvider[0].DiffChoice[0] != "cheap" {
		t.Fatalf("expected optional provider to use its lower-cost form, got cost=%d diffs=%#v", withProvider[0].TotalCost, withProvider[0].DiffChoice)
	}

	withoutProvider, _ := service.Optimize(2, 2, 0, 0, nil, nil, nil, nil, nil, []int{1}, nil, nil, 100, "CN", true, []int{100}, nil, nil, 0, nil)
	if len(withoutProvider) == 0 || withoutProvider[0].TotalBond != 200 {
		t.Fatalf("expected no party bonus without provider, got %#v", withoutProvider)
	}

	disabled, _ := service.Optimize(2, 2, 0, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "CN", false, []int{100}, nil, nil, 0, nil)
	if len(disabled) == 0 || disabled[0].TotalBond != 200 {
		t.Fatalf("expected disabled event bonuses to be ignored, got %#v", disabled)
	}
}

func setupBond15Repo(t *testing.T, servantsJson string) *CalculatorService {
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, "names"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"servants.json":     servantsJson,
		"ces.json":          `[]`,
		"names/traits.json": `{}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dataDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := repository.NewRepository(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repo.Close() })
	return NewCalculatorService(repo)
}

func containsSvt(ids []int, id int) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

func TestOptimizeBond15FullProviderFillsEmptySlot(t *testing.T) {
	service := setupBond15Repo(t, `[
		{"id":1,"name":"a","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":2,"name":"b","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":3,"name":"c","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":4,"name":"d","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":5,"name":"maxed","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}}
	]`)

	// 已满15绊的5号位自身收益为0，但给4个队友各+25%：4*100 + 4*25 = 500
	teams, _ := service.Optimize(10, 5, 0, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "CN", false, nil, []int{5}, []bool{true}, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected a team")
	}
	if teams[0].TotalBond != 500 || teams[0].Bond15Bonus != 100 {
		t.Fatalf("expected bond=500 bonus15=100, got %#v", teams[0])
	}
	if len(teams[0].Servants) != 5 || !containsSvt(teams[0].Servants, 5) {
		t.Fatalf("expected the full bond-15 servant to fill the empty slot, got %#v", teams[0].Servants)
	}
}

func TestOptimizeBond15NotFullProviderEarnsNormally(t *testing.T) {
	service := setupBond15Repo(t, `[
		{"id":1,"name":"a","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":2,"name":"b","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":3,"name":"c","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":4,"name":"d","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":5,"name":"almost","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}}
	]`)

	// 未满16绊的15绊从者（日服）自身正常获得羁绊，同时全队+25%：5*100 + 5*25 = 625
	teams, _ := service.Optimize(10, 5, 0, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "JP", false, nil, []int{5}, []bool{false}, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected a team")
	}
	if teams[0].TotalBond != 625 || teams[0].Bond15Bonus != 125 {
		t.Fatalf("expected bond=625 bonus15=125, got %#v", teams[0])
	}
	if len(teams[0].Servants) != 5 || !containsSvt(teams[0].Servants, 5) {
		t.Fatalf("expected the bond-15 servant in team, got %#v", teams[0].Servants)
	}
}

func TestOptimizeBond15FullIncludedServantGrantsPartyBuff(t *testing.T) {
	service := setupBond15Repo(t, `[
		{"id":1,"name":"a","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":2,"name":"b","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":3,"name":"c","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":4,"name":"d","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":5,"name":"required-maxed","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}}
	]`)

	// 必选的已满15绊从者收益为0，队友各+25%：4*100 + 4*25 = 500
	teams, _ := service.Optimize(10, 5, 0, 0, nil, nil, nil, []int{5}, []string{"default"}, nil, nil, nil, 100, "CN", false, nil, []int{5}, []bool{true}, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected a team")
	}
	if teams[0].TotalBond != 500 || teams[0].Bond15Bonus != 100 {
		t.Fatalf("expected bond=500 bonus15=100, got %#v", teams[0])
	}
	if len(teams[0].Servants) != 5 || !containsSvt(teams[0].Servants, 5) {
		t.Fatalf("expected the required servant in team, got %#v", teams[0].Servants)
	}
}

func TestOptimizeBond15ExcludedServantIsIgnored(t *testing.T) {
	service := setupBond15Repo(t, `[
		{"id":1,"name":"a","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":2,"name":"b","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":5,"name":"excluded-maxed","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}}
	]`)

	// 排除优先于15绊配置：5号被排除后不得作为buff位入队
	teams, _ := service.Optimize(10, 5, 0, 0, nil, nil, nil, nil, nil, []int{5}, nil, nil, 100, "CN", false, nil, []int{5}, []bool{true}, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected a team")
	}
	if teams[0].TotalBond != 200 || teams[0].Bond15Bonus != 0 {
		t.Fatalf("expected bond=200 bonus15=0, got %#v", teams[0])
	}
	if containsSvt(teams[0].Servants, 5) {
		t.Fatalf("expected excluded servant to stay out, got %#v", teams[0].Servants)
	}
}

func TestOptimizeBond15MultipleProvidersPickCheapest(t *testing.T) {
	service := setupBond15Repo(t, `[
		{"id":1,"name":"a","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":2,"name":"b","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":3,"name":"c","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":5,"name":"maxed-expensive","diff":{"default":{"name":"Default","traits":[],"cost":3,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}},
		{"id":6,"name":"maxed-cheap","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}}
	]`)

	// 两个已满15绊provider叠加+50%：3*100 + 3*50 = 450
	teams, _ := service.Optimize(10, 5, 0, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "CN", false, nil, []int{5, 6}, []bool{true, true}, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected a team")
	}
	if teams[0].TotalBond != 450 || teams[0].Bond15Bonus != 150 {
		t.Fatalf("expected bond=450 bonus15=150, got %#v", teams[0])
	}
	if len(teams[0].Servants) != 5 || !containsSvt(teams[0].Servants, 5) || !containsSvt(teams[0].Servants, 6) {
		t.Fatalf("expected both providers in team, got %#v", teams[0].Servants)
	}
}

func TestOptimizeBond15FullEventProviderStacksWithEventBuff(t *testing.T) {
	service := setupBond15Repo(t, `[
		{"id":1,"name":"a","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_party_bonuses":{},"event_extra_bonuses":{}},
		{"id":2,"name":"b","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_party_bonuses":{},"event_extra_bonuses":{}},
		{"id":3,"name":"c","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_party_bonuses":{},"event_extra_bonuses":{}},
		{"id":4,"name":"d","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_party_bonuses":{},"event_extra_bonuses":{}},
		{"id":5,"name":"mash","diff":{"default":{"name":"Default","traits":[],"cost":1,"img":""}},"event_bonuses":{},"event_party_bonuses":{"CN":[{"id":100,"name":"event","bonus":5}]},"event_extra_bonuses":{}}
	]`)

	// 已满15绊的活动全局buff提供者：自身收益0，队友各得活动5%（折算进自身收益）与15绊25%
	// 4*(100+5) + 4*25 = 520
	teams, _ := service.Optimize(10, 5, 0, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "CN", true, []int{100}, []int{5}, []bool{true}, 0, nil)
	if len(teams) == 0 {
		t.Fatal("expected a team")
	}
	if teams[0].TotalBond != 520 || teams[0].Bond15Bonus != 100 {
		t.Fatalf("expected bond=520 bonus15=100, got %#v", teams[0])
	}
	if len(teams[0].Servants) != 5 || !containsSvt(teams[0].Servants, 5) {
		t.Fatalf("expected the event provider in team, got %#v", teams[0].Servants)
	}

	// 不启用活动加成时退化为普通已满15绊位：4*100 + 4*25 = 500
	plain, _ := service.Optimize(10, 5, 0, 0, nil, nil, nil, nil, nil, nil, nil, nil, 100, "CN", false, nil, []int{5}, []bool{true}, 0, nil)
	if len(plain) == 0 || plain[0].TotalBond != 500 {
		t.Fatalf("expected bond=500 without event bonus, got %#v", plain)
	}
}

func TestOptimizeGrandServantCarriesExtraFreeCE(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, "names"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"servants.json": `[
			{"id":1,"name":"grand","diff":{"default":{"name":"Default","traits":[1],"cost":4,"img":""}},"event_bonuses":{},"event_extra_bonuses":{}}
		]`,
		"ces.json": `[
			{"id":11,"name":"a","img":"","cost":12,"filters":[[[1],20]]},
			{"id":12,"name":"b","img":"","cost":9,"filters":[[[1],10]]},
			{"id":13,"name":"c","img":"","cost":5,"filters":[[[1],5]]}
		]`,
		"names/traits.json": `{}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dataDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := repository.NewRepository(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	service := NewCalculatorService(repo)
	run := func(costLimit, grandCount int) (int, int, int) {
		teams, _ := service.Optimize(costLimit, 1, 1, 0, nil, nil, nil, []int{1}, []string{"default"}, nil, nil, nil, 100, "CN", false, nil, nil, nil, grandCount, nil)
		if len(teams) == 0 {
			t.Fatal("expected a team")
		}
		return len(teams[0].CraftEssences), teams[0].TotalCost, teams[0].TotalBond
	}

	// 普通从者只能带一张
	if ces, cost, bond := run(100, 0); ces != 1 || cost != 16 || bond != 120 {
		t.Fatalf("normal: got ces=%d cost=%d bond=%d", ces, cost, bond)
	}
	// 戴冠从者带两张，cost最高的一张免费：4 + 9 = 13
	if ces, cost, bond := run(13, 1); ces != 2 || cost != 13 || bond != 130 {
		t.Fatalf("grand: got ces=%d cost=%d bond=%d", ces, cost, bond)
	}
	// cost不足以再带9费礼装时，改带5费：4 + 5 = 9
	if ces, cost, bond := run(12, 1); ces != 2 || cost != 9 || bond != 125 {
		t.Fatalf("grand tight: got ces=%d cost=%d bond=%d", ces, cost, bond)
	}
}

// 与穷举结果对比，验证冠位人数由队伍实际成员决定时求解仍是最优的
func TestOptimizeGrandServantsMatchesBruteForce(t *testing.T) {
	type obj = map[string]any
	for seed := int64(0); seed < 150; seed++ {
		rng := rand.New(rand.NewSource(seed))
		dataDir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dataDir, "names"), 0755); err != nil {
			t.Fatal(err)
		}
		const svtN, ceN = 7, 6
		svtCost, svtTrait := [svtN]int{}, [svtN]int{}
		servants := []obj{}
		for i := range svtN {
			svtCost[i], svtTrait[i] = []int{3, 4, 7, 12, 16}[rng.Intn(5)], 1+rng.Intn(3)
			servants = append(servants, obj{"id": i + 1, "name": "s", "diff": obj{"default": obj{"name": "d", "traits": []int{svtTrait[i]}, "cost": svtCost[i], "img": ""}}, "event_bonuses": obj{}, "event_extra_bonuses": obj{}})
		}
		ceCost, ceTrait, ceEffect := [ceN]int{}, [ceN]int{}, [ceN]int{}
		ces := []obj{}
		for i := range ceN {
			ceCost[i], ceTrait[i], ceEffect[i] = []int{3, 5, 9, 12}[rng.Intn(4)], rng.Intn(4), []int{5, 10, 20}[rng.Intn(3)]
			traits := []int{}
			if ceTrait[i] > 0 {
				traits = []int{ceTrait[i]}
			}
			ces = append(ces, obj{"id": 100 + i, "name": "c", "img": "", "cost": ceCost[i], "filters": []any{[]any{traits, ceEffect[i]}}})
		}
		for name, content := range map[string]any{"servants.json": servants, "ces.json": ces, "names/traits.json": obj{}} {
			raw, _ := json.Marshal(content)
			if err := os.WriteFile(filepath.Join(dataDir, name), raw, 0644); err != nil {
				t.Fatal(err)
			}
		}
		repo, err := repository.NewRepository(dataDir)
		if err != nil {
			t.Fatal(err)
		}
		service := NewCalculatorService(repo)

		costLimit, svtLimit, ceLimit := 15+rng.Intn(50), 1+rng.Intn(4), rng.Intn(4)
		grandCount := rng.Intn(2) * rng.Intn(svtLimit+1)
		grand, isGrand := []int{}, [svtN]bool{}
		for i := range svtN {
			if rng.Intn(5) < 2 {
				grand, isGrand[i] = append(grand, i+1), true
			}
		}
		include, includeDiff := []int{}, []string{}
		if rng.Intn(3) == 0 {
			include, includeDiff = []int{1 + rng.Intn(svtN)}, []string{"default"}
		}

		best := 0
		for sm := 1; sm < 1<<svtN; sm++ {
			count, base, g := 0, 0, 0
			for i := range svtN {
				if sm>>i&1 == 1 {
					count++
					base += svtCost[i]
					if isGrand[i] {
						g++
					}
				}
			}
			if count > svtLimit || (len(include) > 0 && sm>>(include[0]-1)&1 == 0) {
				continue
			}
			g = max(g, grandCount)
			for cm := range 1 << ceN {
				picked, costs := 0, []int{}
				for c := range ceN {
					if cm>>c&1 == 1 {
						picked++
						costs = append(costs, ceCost[c])
					}
				}
				if picked > ceLimit+g {
					continue
				}
				total := base
				for range min(g, picked) { // 免除最贵的g张
					top := 0
					for i := range costs {
						if costs[i] > costs[top] {
							top = i
						}
					}
					costs = append(costs[:top], costs[top+1:]...)
				}
				for _, cost := range costs {
					total += cost
				}
				if total > costLimit {
					continue
				}
				bond := 0
				for i := range svtN {
					if sm>>i&1 == 0 {
						continue
					}
					percent := 100
					for c := range ceN {
						if cm>>c&1 == 1 && (ceTrait[c] == 0 || ceTrait[c] == svtTrait[i]) {
							percent += ceEffect[c]
						}
					}
					bond += percent
				}
				best = max(best, bond)
			}
		}

		teams, _ := service.Optimize(costLimit, svtLimit, ceLimit, 0, nil, nil, nil, include, includeDiff, nil, nil, nil, 100, "CN", false, nil, nil, nil, grandCount, grand)
		got := 0
		if len(teams) > 0 {
			got = teams[0].TotalBond
			if teams[0].TotalCost > costLimit {
				t.Fatalf("seed %d: cost %d exceeds %d", seed, teams[0].TotalCost, costLimit)
			}
		}
		if got != best {
			t.Fatalf("seed %d: got %d, brute force %d", seed, got, best)
		}
		repo.Close()
	}
}
