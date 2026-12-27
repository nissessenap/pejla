package trial

type Order struct {
	Country string
	Weight  int
	Express bool
}

func Shipping(orders []Order, home string, free, member bool, limit int) int {
	total := 0
	for _, o := range orders {
		if o.Weight > 0 {
			if o.Country == home {
				if o.Express && !free && !member {
					total += 20
				}
			} else if o.Weight > limit {
				total += 50
			}
		}
	}
	return total
}
