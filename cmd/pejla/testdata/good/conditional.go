package shop

func freeShipping(total int, member bool) bool {
	return total > 500 || member
}
