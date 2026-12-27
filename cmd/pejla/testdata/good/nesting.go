package shop

func countSold(orders [][]string, product string) int {
	sold := 0
	for _, order := range orders {
		for _, line := range order {
			if line == product {
				sold++
			}
		}
	}
	return sold
}
