package shop

func shippingCost(country string, grams int, express, member bool) int {
	cost := 0
	switch country {
	case "SE":
		cost = 40
	case "NO":
		cost = 60
	case "DK":
		cost = 55
	case "FI":
		cost = 65
	}
	if grams > 1000 {
		cost += 20
	}
	if grams > 5000 {
		cost += 80
	}
	if express {
		cost *= 2
	}
	if member {
		cost /= 2
	}
	return cost
}
