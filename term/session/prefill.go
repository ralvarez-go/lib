package session

// prefillForm seeds the open form with the values remembered for the target.
func (m *Model) prefillForm() {
	if m.prefill == nil || m.form == nil {
		return
	}
	for field, value := range m.prefill.Values(pathBelow(m.root, m.target)) {
		m.form.SetValue(field, value)
	}
}

// recordPrefill remembers the open form's values for the target, so the next
// open starts from them. Secret fields are omitted by Form.Values.
func (m *Model) recordPrefill() {
	if m.prefill == nil || m.form == nil {
		return
	}
	command := pathBelow(m.root, m.target)
	for field, value := range m.form.Values() {
		m.prefill.SetValue(command, field, value)
	}
}
