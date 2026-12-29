package shop

func freeShipping(total int, member, abroad, heavy bool) bool {
	return total > 500 || member && !abroad && !heavy
}
