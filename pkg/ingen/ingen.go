package ingen

type Interface interface {
	hidden()
}

type Impl struct{}

func (Impl) hidden() {}

var _ Interface = Impl{}

var _ Interface = &Impl{}
