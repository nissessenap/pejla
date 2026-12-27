package shop

func freeShipping(total int, member, abroad bool) bool {
	return total > 500 || member && !abroad
}
