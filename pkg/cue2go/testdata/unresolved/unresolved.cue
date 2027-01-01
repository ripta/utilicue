package unresolved

#Item: {
	size: int
}

#Unresolved: Self={
	name: string

	items: [string]: #Item
	items: (Self.name): size: 1
}
