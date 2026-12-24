import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  UiNodeInteractionsCreate,
  UiNodeInteractionsDelete,
  UiNodeInteractionsUpdate,
  UiNodeStatesCreate,
  UiNodeStatesDelete,
  UiNodeStatesUpdate,
} from '../../../wailsjs/go/main/App'
import type { uiux } from '../../../wailsjs/go/models'
import NodeDefsPanel from './NodeDefsPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  UiNodeInteractionsCreate: vi.fn(),
  UiNodeInteractionsDelete: vi.fn(),
  UiNodeInteractionsUpdate: vi.fn(),
  UiNodeStatesCreate: vi.fn(),
  UiNodeStatesDelete: vi.fn(),
  UiNodeStatesUpdate: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedStateCreate = vi.mocked(UiNodeStatesCreate)
const mockedStateUpdate = vi.mocked(UiNodeStatesUpdate)
const mockedStateDelete = vi.mocked(UiNodeStatesDelete)
const mockedInteractionCreate = vi.mocked(UiNodeInteractionsCreate)
const mockedInteractionUpdate = vi.mocked(UiNodeInteractionsUpdate)
const mockedInteractionDelete = vi.mocked(UiNodeInteractionsDelete)

const NODE = {
  id: 'n1',
  projectId: 'p1',
  pageId: 'pg1',
  nodeKey: 'produk-btn-01',
  tag: 'button',
  label: 'Simpan',
  parentId: '',
  parentKey: '',
  classes: '',
  tailwindClasses: '',
  positionJson: '{}',
  specJson: '{}',
  createdAt: '',
  updatedAt: '',
  lastChangedVersion: 1,
} as unknown as uiux.Node

function stateRow(over: Partial<Record<string, unknown>> = {}): uiux.NodeState {
  return {
    id: 'st1',
    projectId: 'p1',
    nodeId: 'n1',
    state: 'hover',
    specJson: '{"color":"#fff"}',
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as uiux.NodeState
}

function interactionRow(over: Partial<Record<string, unknown>> = {}): uiux.Interaction {
  return {
    id: 'ix1',
    projectId: 'p1',
    nodeId: 'n1',
    event: 'click',
    effectType: 'navigate',
    target: '/sukses',
    specJson: '{}',
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as uiux.Interaction
}

function mountPanel(
  states: uiux.NodeState[] = [],
  interactions: uiux.Interaction[] = [],
  node: uiux.Node | null = NODE,
) {
  return mount(NodeDefsPanel, {
    props: { projectId: 'p1', node, states, interactions },
  })
}

describe('NodeDefsPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.clearAllMocks()
    mockedStateCreate.mockReset()
    mockedStateUpdate.mockReset()
    mockedStateDelete.mockReset()
    mockedInteractionCreate.mockReset()
    mockedInteractionUpdate.mockReset()
    mockedInteractionDelete.mockReset()
  })

  it('tanpa node terpilih hanya menampilkan petunjuk', () => {
    const wrapper = mountPanel([], [], null)
    expect(wrapper.text()).toContain(id.uiux.defs.selectNode)
    expect(wrapper.find('[data-states-section]').exists()).toBe(false)
    expect(mockedStateCreate).not.toHaveBeenCalled()
  })

  it('menambah state node dan menampilkan error backend', async () => {
    const wrapper = mountPanel()
    await wrapper.find('#state-name').setValue('hover')
    await wrapper.find('#state-spec').setValue('{"color":"#fff"}')
    mockedStateCreate.mockResolvedValueOnce(stateRow())
    await wrapper.find('[data-action="add-state"]').trigger('click')
    await flushPromises()

    expect(mockedStateCreate).toHaveBeenCalledWith('p1', 'n1', { state: 'hover', specJson: '{"color":"#fff"}' })
    expect(wrapper.emitted('changed')).toHaveLength(1)
    expect((wrapper.find('#state-spec').element as HTMLTextAreaElement).value).toBe('{}')

    mockedStateCreate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'State tidak valid.', details: { field: 'state' } }),
    )
    await wrapper.find('[data-action="add-state"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-state-error]').text()).toContain('State tidak valid.')
  })

  it('mengubah dan menghapus state yang ada dengan konfirmasi', async () => {
    const st = stateRow()
    const wrapper = mountPanel([st])

    await wrapper.find('[data-action="edit-state"]').trigger('click')
    await wrapper.find('[data-edit-state-name]').setValue('focus')
    await wrapper.find('[data-edit-state-spec]').setValue('{"outline":"2px"}')
    mockedStateUpdate.mockResolvedValueOnce(stateRow({ state: 'focus' }))
    await wrapper.find('[data-action="save-state"]').trigger('click')
    await flushPromises()
    expect(mockedStateUpdate).toHaveBeenCalledWith('p1', 'n1', 'st1', { state: 'focus', specJson: '{"outline":"2px"}' })
    expect(wrapper.emitted('changed')).toHaveLength(1)

    await wrapper.find('[data-action="delete-state"]').trigger('click')
    expect(mockedStateDelete).not.toHaveBeenCalled()
    mockedStateDelete.mockResolvedValueOnce(undefined)
    await wrapper.find('[data-action="confirm-delete-state"]').trigger('click')
    await flushPromises()
    expect(mockedStateDelete).toHaveBeenCalledWith('p1', 'n1', 'st1')
    expect(wrapper.emitted('changed')).toHaveLength(2)
  })

  it('menambah, mengubah, dan menghapus interaksi node', async () => {
    const ix = interactionRow()
    const wrapper = mountPanel([], [ix])

    await wrapper.find('#interaction-event').setValue('Click')
    await wrapper.find('#interaction-effect').setValue('show_modal')
    await wrapper.find('#interaction-target').setValue('#modal-produk')
    await wrapper.find('#interaction-spec').setValue('{"closable":true}')
    mockedInteractionCreate.mockResolvedValueOnce(interactionRow({ event: 'click', effectType: 'show_modal' }))
    await wrapper.find('[data-action="add-interaction"]').trigger('click')
    await flushPromises()
    expect(mockedInteractionCreate).toHaveBeenCalledWith('p1', 'n1', {
      event: 'Click',
      effectType: 'show_modal',
      target: '#modal-produk',
      specJson: '{"closable":true}',
    })
    expect(wrapper.emitted('changed')).toHaveLength(1)

    mockedInteractionCreate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Effect type tidak valid.', details: { field: 'effectType' } }),
    )
    await wrapper.find('[data-action="add-interaction"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-interaction-error]').text()).toContain('Effect type tidak valid.')

    await wrapper.find('[data-action="edit-interaction"]').trigger('click')
    await wrapper.find('[data-edit-interaction-target]').setValue('/keranjang')
    mockedInteractionUpdate.mockResolvedValueOnce(interactionRow({ target: '/keranjang' }))
    await wrapper.find('[data-action="save-interaction"]').trigger('click')
    await flushPromises()
    expect(mockedInteractionUpdate).toHaveBeenCalledWith('p1', 'n1', 'ix1', {
      event: 'click',
      effectType: 'navigate',
      target: '/keranjang',
      specJson: '{}',
    })

    await wrapper.find('[data-action="delete-interaction"]').trigger('click')
    mockedInteractionDelete.mockResolvedValueOnce(undefined)
    await wrapper.find('[data-action="confirm-delete-interaction"]').trigger('click')
    await flushPromises()
    expect(mockedInteractionDelete).toHaveBeenCalledWith('p1', 'n1', 'ix1')
    expect(wrapper.emitted('changed')).toHaveLength(3)
  })
})
