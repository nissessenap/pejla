package main

import (
	"os"
	"strings"
	"testing"
)

// samplesOfSimilar has the same function in every language. It is without the first line, which has the name.
var samplesOfSimilar = []struct {
	file, comment, function, body string
}{
	{"go", "//", "func NAME(orders []Order, home string) int {\n", `	total := 0
	for _, order := range orders {
		cost := order.Weight * pricePerKilo
		if order.Country != home {
			cost += customsFee
		}
		log.Printf("order %s costs %d", order.ID, cost)
		total += cost
	}
	if total > maxShipping {
		total = maxShipping
	}
	log.Printf("%d orders cost %d", len(orders), total)
	return total
}
`},
	{"py", "#", "def NAME(orders, home):\n", `    total = 0
    for order in orders:
        cost = order.weight * price_per_kilo
        if order.country != home:
            cost += customs_fee
        log.info("order %s costs %d", order.id, cost)
        total += cost
    if total > max_shipping:
        total = max_shipping
    log.info("%d orders cost %d", len(orders), total)
    log.info("%s has %d kilos", home, sum(o.weight for o in orders))
    log.info("%s has %d orders", home, len(orders))
    return total
`},
	{"scala", "//", "def NAME(orders: Seq[Order], home: String): Int = {\n", `  var total = 0
  for (order <- orders) {
    var cost = order.weight * pricePerKilo
    if (order.country != home) {
      cost += customsFee
    }
    log.info("order {} costs {}", order.id, cost)
    total += cost
  }
  if (total > maxShipping) {
    total = maxShipping
  }
  log.info("{} orders cost {}", orders.size, total)
  total
}
`},
	{"ts", "//", "export function NAME(orders: Order[], home: string): number {\n", `  let total = 0;
  for (const order of orders) {
    let cost = order.weight * pricePerKilo;
    if (order.country !== home) {
      cost += customsFee;
    }
    log.info("order costs", order.id, cost);
    total += cost;
  }
  if (total > maxShipping) {
    total = maxShipping;
  }
  log.info("orders cost", orders.length, total);
  return total;
}
`},
}

// Someone copies a function and changes a bit here and there, and then accepts that or fixes it.
func TestSimilarFunctions(t *testing.T) {
	for _, c := range samplesOfSimilar {
		t.Run(c.file, func(t *testing.T) {
			start := ""
			if c.file == "go" {
				start = "package shop\n\n"
			}
			old := start + strings.Replace(c.function, "NAME", "shipping", 1) + c.body
			// Spread out, so that no part is a copy.
			changes := strings.NewReplacer("total = 0", "sum = 0", "total := 0", "sum := 0", "+= cost\n", "+= paid\n", "customs", "return", "osts", "osts back")
			similar := start + strings.Replace(c.function, "NAME", "returning", 1) + changes.Replace(c.body)
			inRepo(t)
			write(t, "shipping."+c.file, old)
			git(t, "add", ".")
			git(t, "commit", "-qm", "old code")
			git(t, "checkout", "-qb", "work")

			write(t, "returning."+c.file, similar)
			out := reviewed(t, exitProblems, "returning\nshipping."+c.file+":", " shipping\n  similar ", ", should be below 75\n", "Problems: 1. Functions touched: 1.")
			if !strings.HasPrefix(out, "returning."+c.file+":") {
				t.Errorf("the one that the change touched is not first:\n%s", out)
			}

			accept := func(code string) string {
				return start + c.comment + " pejla:accept similar; returns will change soon\n" + strings.TrimPrefix(code, start)
			}
			write(t, "returning."+c.file, accept(similar))
			reviewed(t, exitProblems, `returning, accepted: "returns will change soon"`, "Problems: 1.")
			write(t, "shipping."+c.file, accept(old))
			reviewed(t, exitOK, "Problems: 0.", "Accepted problems not shown: 1.")

			if err := os.Remove("returning." + c.file); err != nil {
				t.Fatal(err)
			}
			write(t, "shipping."+c.file, old)
			reviewed(t, exitOK, "Problems: 0. Functions touched: 0.")
		})
	}
}

// The other function isn't in the change, so pejla has to read a file that didn't change. One that it can't read is an error.
func TestSimilarToBrokenFile(t *testing.T) {
	inRepo(t)
	write(t, "broken.py", "def f(:\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "broken")
	git(t, "checkout", "-qb", "work")
	write(t, "b.go", "package a\n")
	reviewed(t, exitOK, "Problems: 0.")
	write(t, "b.py", "def g():\n    pass\n")
	reviewed(t, exitError, "because of an error: broken.py\n")
}

func TestSimilarOnGitHub(t *testing.T) {
	inRepo(t)
	c := samplesOfSimilar[0]
	for _, name := range []string{"one", "two", "three"} {
		body := strings.NewReplacer("total := 0", name+" := 0", "+= cost\n", "+= "+name+"\n", "customs", name).Replace(c.body)
		write(t, name+".go", "package shop\n\n"+strings.Replace(c.function, "NAME", name, 1)+body)
	}
	_, stdout, _ := execute(t, "review", "--all", "--github")
	const want = "::warning file=one.go,line=3,title=pejla::similar 9"
	if !strings.Contains(stdout, want) || !strings.Contains(stdout, ", should be below 75: one is like three.go:3-18 three and 1 more\n") {
		t.Errorf("no warning in\n%s", stdout)
	}
}
