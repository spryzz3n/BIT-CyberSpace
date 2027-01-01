import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { apiCalls, mockApi, reply } from '../../test/api'
import { renderApp, setSession } from '../../test/renderApp'

const draft = (patch: Record<string, unknown> = {}) => ({
  id: 2, sequence: 2, name: 'Level 2', title: 'Web scenarios', instructions: '', durationMinutes: 60,
  questionsPerAttempt: 2, passPercent: 60, status: 'draft', built: true, questionCount: 0, attempts: 0, questions: [], ...patch,
})

const question = (id: number, marks: number, image = '') => ({
  id, code: `q-0${id}`, prompt: `Scenario ${id}`, type: 'scenario', capture: '', capturePresent: false, difficulty: '', timesDealt: 0, image, marks,
  answers: [{ id: id * 10, prompt: 'Flag', marks }], files: [],
  rules: { default: { for: 'off', students: [] }, omit: { for: 'off', students: [] } },
})

describe('level builder', () => {
  beforeEach(() => setSession('admin'))

  it('creates a level and opens it', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/levels', { levels: [{ ...draft(), id: 1, sequence: 1, name: 'Level 1', built: false, status: 'published' }] })
    mockApi('POST', '/api/v1/admin/levels', draft())
    mockApi('GET', '/api/v1/admin/levels/2', draft())
    renderApp('/admin/levels')

    expect(await screen.findByText('Imported')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /New level/ }))
    const form = screen.getByRole('dialog')
    expect(within(form).getByLabelText(/Level name/)).toHaveValue('Level 2')
    await user.clear(within(form).getByLabelText(/Questions per student/))
    await user.type(within(form).getByLabelText(/Questions per student/), '2')
    await user.click(within(form).getByRole('button', { name: 'Create level' }))

    expect(await screen.findByRole('heading', { name: 'Level 2' })).toBeInTheDocument()
    expect(apiCalls('POST', '/api/v1/admin/levels')[0].body).toMatchObject({ name: 'Level 2', questionsPerAttempt: 2, passPercent: 80 })
  })

  it('adds a question with its image and weighted answers', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/levels/2', draft())
    mockApi('GET', '/api/v1/admin/lab-images', { available: true, images: ['juice-shop:latest', 'scenario2-web:latest'] })
    mockApi('POST', '/api/v1/admin/levels/2/questions', draft({ questionCount: 1, questions: [question(1, 30, 'scenario2-web')] }))
    renderApp('/admin/levels/2')

    // Publishing waits until the bank holds as many questions as are dealt.
    expect(await screen.findByRole('button', { name: /Publish/ })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: /Add question/ }))
    const form = screen.getByRole('dialog')
    await user.type(within(form).getByLabelText(/^Question/), 'Log in as admin.')
    // No lab is the default; choosing one asks for an image on the server.
    expect(within(form).getByLabelText('No lab')).toBeChecked()
    expect(within(form).queryByLabelText(/Docker image/)).not.toBeInTheDocument()
    await user.click(within(form).getByLabelText('Use an image on the server'))
    const image = within(form).getByLabelText(/Docker image/)
    expect(await within(form).findByText('2 image(s) on the server.')).toBeInTheDocument()
    await user.type(image, 'scenario2-we')
    expect(within(form).getByRole('status')).toHaveTextContent('No image with this name')
    await user.type(image, 'b')
    expect(within(form).getByRole('status')).toHaveTextContent('This image is on the server.')
    await user.type(within(form).getByLabelText(/Expected answer/), 'FLAG{{web}')
    await user.click(within(form).getByRole('button', { name: /Add answer/ }))
    const prompts = within(form).getAllByLabelText(/prompt$/)
    await user.type(prompts[1], 'Database name')
    await user.type(within(form).getAllByLabelText(/Expected answer/)[1], 'shop')
    const marks = within(form).getAllByLabelText('Marks')
    await user.clear(marks[1])
    await user.type(marks[1], '20')
    expect(within(form).getByText('Question worth 30 marks')).toBeInTheDocument()
    await user.click(within(form).getByRole('button', { name: 'Save question' }))

    expect(await screen.findByText('Question added.')).toBeInTheDocument()
    expect(apiCalls('POST', '/api/v1/admin/levels/2/questions')[0].body).toEqual({
      type: 'scenario',
      prompt: 'Log in as admin.',
      image: 'scenario2-web',
      answers: [
        { prompt: 'Flag', answer: 'FLAG{web}', marks: 10 },
        { prompt: 'Database name', answer: 'shop', marks: 20 },
      ],
    })
  })

  it('keeps the form open when the server refuses the image', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/levels/2', draft({ questions: [question(1, 30, 'old-web:v1')] }))
    mockApi('GET', '/api/v1/admin/lab-images', { available: true, images: ['scenario2-web:latest'] })
    mockApi('PUT', '/api/v1/admin/levels/2/questions/1',
      reply(400, { code: 'invalid_input', message: 'the image old-web:v1 is not on the server.' }))
    renderApp('/admin/levels/2')

    await user.click(await screen.findByRole('button', { name: 'Edit q-01' }))
    const form = screen.getByRole('dialog')
    expect(within(form).getByLabelText('Use an image on the server')).toBeChecked()
    expect(await within(form).findByText('No image with this name is on the server.')).toBeInTheDocument()
    await user.click(within(form).getByRole('button', { name: 'Save question' }))
    expect(await screen.findByText('the image old-web:v1 is not on the server.')).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()

    // Choosing no lab clears the image.
    mockApi('PUT', '/api/v1/admin/levels/2/questions/1', draft({ questions: [question(1, 30)] }))
    await user.click(within(form).getByLabelText('No lab'))
    await user.click(within(form).getByRole('button', { name: 'Save question' }))
    expect(await screen.findByText('Question saved.')).toBeInTheDocument()
    expect(apiCalls('PUT').at(-1)?.body).toMatchObject({ image: '' })
  })

  it.each([
    ['Docker is not connected', { available: false, images: [] }, /cannot be checked/],
    ['the list fails to load', reply(503, { code: 'images_unavailable', message: 'Docker did not answer.' }), /Docker did not answer. You can still type a name/],
  ])('still accepts a typed name when %s', async (_, response, status) => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/levels/2', draft())
    mockApi('GET', '/api/v1/admin/lab-images', response)
    renderApp('/admin/levels/2')
    await user.click(await screen.findByRole('button', { name: /Add question/ }))
    const form = screen.getByRole('dialog')
    await user.click(within(form).getByLabelText('Use an image on the server'))
    expect(await within(form).findByText(status)).toBeInTheDocument()
    expect(within(form).getByLabelText(/Docker image/)).toBeEnabled()
  })

  it('edits a level students have taken as a new version', async () => {
    const user = userEvent.setup()
    const taken = { attempts: 3, questionCount: 2, questions: [question(1, 30), question(2, 20)] }
    mockApi('GET', '/api/v1/admin/levels/2', draft({ ...taken, status: 'published' }))
    mockApi('POST', '/api/v1/admin/levels/2/unpublish', draft(taken))
    renderApp('/admin/levels/2')

    await user.click(await screen.findByRole('button', { name: /Unpublish to edit/ }))
    const dialog = screen.getByRole('alertdialog')
    expect(dialog).toHaveTextContent(/keep the questions they were taken with/)
    await user.click(within(dialog).getByRole('button', { name: 'Unpublish' }))

    expect(await screen.findByRole('button', { name: 'Edit q-01' })).toBeInTheDocument()
    expect(screen.getByText(/Your changes apply to new attempts only; the 3 attempt/)).toBeInTheDocument()
  })

  it('deletes a published level and says what happens to its attempts', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/levels/2', draft({ status: 'published', attempts: 3 }))
    mockApi('GET', '/api/v1/admin/levels', { levels: [] })
    let answer: unknown = reply(409, { code: 'level_in_use', message: 'Students are taking this level right now.' })
    mockApi('DELETE', '/api/v1/admin/levels/2', () => answer)
    renderApp('/admin/levels/2')

    const remove = async () => {
      await user.click(await screen.findByRole('button', { name: 'Delete level' }))
      const dialog = screen.getByRole('alertdialog')
      expect(dialog).toHaveTextContent('The 3 attempt(s) already made stay in the results.')
      await user.click(within(dialog).getByRole('button', { name: 'Delete' }))
    }
    await remove()
    expect(await screen.findByText('Students are taking this level right now.')).toBeInTheDocument()
    answer = reply(204)
    await remove()
    expect(await screen.findByText('No levels yet')).toBeInTheDocument()
  })

  it('searches and filters the questions, and warns of a missing capture', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/levels/2', draft({ status: 'published', questions: [
      { ...question(1, 50), code: 'wireshark-01', type: 'wireshark', capture: 'lost.pcap', difficulty: 'hard', timesDealt: 4 },
      { ...question(2, 50, 'scenario7'), code: 'nmap-06', type: 'nmap' },
      { ...question(3, 50, 'scenario6'), code: 'nmap-07', type: 'nmap' },
    ] }))
    renderApp('/admin/levels/2')
    const first = await screen.findByRole('article', { name: 'Question wireshark-01' })
    expect(within(first).getByText('Hard')).toBeInTheDocument()
    expect(within(first).getByText('Given 4×')).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent('1 file(s) are missing on the server: lost.pcap')

    await user.selectOptions(screen.getByLabelText('Type'), 'nmap')
    expect(screen.getByText('2 of 3 questions')).toBeInTheDocument()
    await user.type(screen.getByRole('searchbox'), 'SCENARIO6')
    expect(screen.getAllByRole('article')).toHaveLength(1)
    expect(screen.getByRole('article', { name: 'Question nmap-07' })).toBeInTheDocument()
    await user.type(screen.getByRole('searchbox'), 'x')
    await user.click(screen.getByRole('button', { name: 'Show all' }))
    expect(screen.getAllByRole('article')).toHaveLength(3)
  })

  it('has no separate question bank', async () => {
    mockApi('GET', '/api/v1/admin/levels', { levels: [draft()] })
    renderApp('/admin/assessments')
    expect(await screen.findByRole('heading', { name: 'Levels' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Question Bank' })).not.toBeInTheDocument()
  })

  it('makes the imported level editable, keeping question types and captures', async () => {
    const user = userEvent.setup()
    const questions = [
      { ...question(1, 50), code: 'wireshark-01', type: 'wireshark', capture: 'question1.pcap', capturePresent: true },
      { ...question(2, 50, 'scenario1'), code: 'nmap-01', type: 'nmap' },
    ]
    const level = draft({ name: 'Level 1', questionCount: 2, questions })
    mockApi('GET', '/api/v1/admin/levels/2', { ...level, status: 'published', built: false, questionsPerAttempt: 0 })
    mockApi('POST', '/api/v1/admin/levels/2/unpublish', level)
    mockApi('DELETE', '/api/v1/admin/levels/2/questions/1/capture', { ...level, questions: [{ ...questions[0], capture: '' }, questions[1]] })
    mockApi('POST', '/api/v1/admin/levels/2/questions', level)
    renderApp('/admin/levels/2')

    expect(await screen.findByText(/This level was imported/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /Unpublish to edit/ }))
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Unpublish' }))

    await user.click(await screen.findByRole('button', { name: 'Remove question1.pcap' }))
    expect(await screen.findByText('Capture file removed from wireshark-01.')).toBeInTheDocument()
    expect(screen.queryByText('question1.pcap')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /Add question/ }))
    const form = within(screen.getByRole('dialog'))
    await user.type(form.getByLabelText(/^Question/), 'Scan it.')
    await user.type(form.getByLabelText('Expected answer'), 'x')
    await user.selectOptions(form.getByLabelText(/^Type/), 'nmap')
    await user.click(form.getByRole('button', { name: 'Save question' }))
    expect(apiCalls('POST', '/api/v1/admin/levels/2/questions')[0].body).toMatchObject({ type: 'nmap', prompt: 'Scan it.' })
  })

  it('locks a published level and offers unpublishing', async () => {
    mockApi('GET', '/api/v1/admin/levels/2', draft({ status: 'published', questionCount: 2, questions: [question(1, 30), question(2, 20)] }))
    renderApp('/admin/levels/2')

    expect(await screen.findByRole('button', { name: /Unpublish to edit/ })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Add question/ })).not.toBeInTheDocument()
    expect(screen.getByLabelText(/Level name/)).toBeDisabled()
    expect(screen.getByRole('region', { name: 'Readiness' })).toHaveTextContent('50')
  })
})
