import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { apiCalls, mockApi, reply } from '../../test/api'
import { renderApp, setSession } from '../../test/renderApp'

const material = (id: number, section: string, title: string, completed = false) =>
  ({ id, section, kind: 'video', title, url: `https://example.com/${id}`, completed })
const level = {
  id: 7, number: 1, title: 'Networking', prerequisites: 'Linux Level 1', description: '1. Nmap', published: true,
  materials: [material(1, 'official', 'Nmap basics', true), material(2, 'official', 'Wireshark'), material(3, 'extra', 'OSI model')],
}

describe('learning materials for students', () => {
  it('shows saved progress and opens a level', async () => {
    setSession('student')
    mockApi('GET', '/api/v1/learning', { levels: [level] })
    renderApp('/student/learning')
    // The optional material does not count.
    expect(await screen.findByRole('progressbar', { name: '1 of 2 done' })).toHaveAttribute('aria-valuenow', '50')
    await userEvent.click(screen.getByRole('link', { name: 'Networking' }))
    expect(await screen.findByRole('link', { name: 'Wireshark' })).toHaveAttribute('href', 'https://example.com/2')
    expect(screen.getByRole('heading', { name: 'Good to know' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Pass faster' })).not.toBeInTheDocument()
  })

  it('saves a tick and moves the progress bar', async () => {
    setSession('student')
    mockApi('GET', '/api/v1/learning', { levels: [level] })
    mockApi('PUT', '/api/v1/learning/materials/2', reply(204))
    renderApp('/student/learning/7')
    await userEvent.click(await screen.findByRole('checkbox', { name: 'Done: Wireshark' }))
    expect(await screen.findByText('2 of 2 done')).toBeInTheDocument()
    expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '100')
    expect(apiCalls('PUT', '/api/v1/learning/materials/2')[0].body).toEqual({ completed: true })
  })

  it('leaves a tick off when it cannot be saved', async () => {
    setSession('student')
    mockApi('GET', '/api/v1/learning', { levels: [level] })
    mockApi('PUT', '/api/v1/learning/materials/2', reply(500, { code: 'internal_error', message: 'Not saved.' }))
    renderApp('/student/learning/7')
    await userEvent.click(await screen.findByRole('checkbox', { name: 'Done: Wireshark' }))
    expect(await screen.findByText('Not saved.')).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: 'Done: Wireshark' })).not.toBeChecked()
  })
})

describe('managing learning materials', () => {
  it('adds a level with the next number, then a material', async () => {
    setSession('admin')
    const added = { ...level, id: 8, number: 2, title: 'Web', published: false, materials: [] }
    mockApi('GET', '/api/v1/admin/learning', { levels: [level] })
    mockApi('POST', '/api/v1/admin/learning/levels', reply(201, { levels: [level, added] }))
    mockApi('POST', '/api/v1/admin/learning/levels/8/materials', reply(201, { levels: [level, { ...added, materials: [material(9, 'tips', 'SQL cheat sheet')] }] }))
    renderApp('/admin/materials')
    await userEvent.click(await screen.findByRole('button', { name: 'Add level' }))
    expect(screen.getByLabelText(/Level number/)).toHaveValue(2)
    await userEvent.type(screen.getByLabelText('Title'), 'Web')
    await userEvent.click(screen.getByRole('button', { name: 'Save level' }))
    const section = await screen.findByRole('region', { name: 'Level 2: Web' })
    expect(within(section).getByText('Hidden')).toBeInTheDocument()

    await userEvent.click(within(section).getByRole('button', { name: 'Add material' }))
    await userEvent.type(screen.getByLabelText('Title'), 'SQL cheat sheet')
    await userEvent.type(screen.getByLabelText(/Link/), 'https://example.com/9')
    await userEvent.selectOptions(screen.getByLabelText(/Section/), 'tips')
    await userEvent.click(screen.getByRole('button', { name: 'Save material' }))
    expect(await screen.findByText('SQL cheat sheet')).toBeInTheDocument()
    expect(apiCalls('POST', '/api/v1/admin/learning/levels/8/materials')[0].body)
      .toEqual({ title: 'SQL cheat sheet', url: 'https://example.com/9', section: 'tips', kind: 'video' })
  })

  it('keeps the form open when the number is taken', async () => {
    setSession('admin')
    mockApi('GET', '/api/v1/admin/learning', { levels: [level] })
    mockApi('PUT', '/api/v1/admin/learning/levels/7', reply(409, { code: 'conflict', message: 'Another level already has this number.' }))
    renderApp('/admin/materials')
    await userEvent.click(await screen.findByRole('button', { name: 'Edit level' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save level' }))
    expect(await screen.findByText('Another level already has this number.')).toBeInTheDocument()
    expect(screen.getByLabelText('Title')).toHaveValue('Networking')
  })

  it('asks before deleting a level', async () => {
    setSession('admin')
    mockApi('GET', '/api/v1/admin/learning', { levels: [level] })
    mockApi('DELETE', '/api/v1/admin/learning/levels/7', { levels: [] })
    renderApp('/admin/materials')
    await userEvent.click(await screen.findByRole('button', { name: 'Delete level' }))
    expect(screen.getByRole('alertdialog')).toHaveTextContent('The test level and its results are not affected.')
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }))
    expect(await screen.findByText('No materials yet')).toBeInTheDocument()
  })
})
