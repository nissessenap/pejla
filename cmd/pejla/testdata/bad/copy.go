package shop

func shipping(orders []Order, home string) (int, error) {
	total := 0
	for _, order := range orders {
		if order.Weight <= 0 {
			return 0, fmt.Errorf("order %s has no weight", order.ID)
		}
		cost := order.Weight * pricePerKilo
		if order.Country != home {
			cost += customsFee
		}
		total += cost
	}
	if total > maxShipping {
		total = maxShipping
	}
	return total, nil
}
