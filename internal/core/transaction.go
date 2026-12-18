package core

import "github.com/dgavrilov/intact"

type transaction struct {
	failure error
	closed  bool
}

func (tx *transaction) abort(err error) error {
	if tx != nil && tx.failure == nil {
		tx.failure = err
	}
	return err
}

// Edit publishes all changes together. An ignored mutation error also aborts the transaction.
func (d *Document) Edit(fn func(Node) error) error {
	if err := d.ready(); err != nil {
		return err
	}
	if d.active != nil {
		return d.active.abort(intact.ErrTransaction)
	}
	tx := &transaction{}
	work := *d
	work.tx = tx
	d.active = tx
	defer func() {
		d.active = nil
		tx.closed = true
		work.revision = revision{}
		work.original = nil
	}()
	if err := fn(work.At()); err != nil {
		return err
	}
	if tx.failure != nil {
		return tx.failure
	}
	d.revision = work.revision
	return nil
}
