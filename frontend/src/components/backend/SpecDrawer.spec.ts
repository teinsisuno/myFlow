import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  ApiEndpointsCreate,
  ApiEndpointsList,
  ApiEndpointsUnlock,
  ApiEndpointsUpdate,
  BackendBindingGet,
  BackendBindingsCreate,
  BackendBindingsList,
  BackendBindingsUnlock,
  BackendBindingsUpdate,
  DatabaseSchemaList,
  DatabaseSchemaSave,
  ValidationRulesDelete,
  ValidationRulesList,
  ValidationRulesSave,
} from '../../../wailsjs/go/main/App'
import type { backend, uiux } from '../../../wailsjs/go/models'
import SpecDrawer from './SpecDrawer.vue'
import { createPinia, setActivePinia } from 'pinia'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  ApiEndpointsCreate: vi.fn(),
  ApiEndpointsList: vi.fn(),
  ApiEndpointsUnlock: vi.fn(),
  ApiEndpointsUpdate: vi.fn(),
  BackendBindingGet: vi.fn(),
  BackendBindingsCreate: vi.fn(),
  BackendBindingsDelete: vi.fn(),
  BackendBindingsList: vi.fn(),
  BackendBindingsUnlock: vi.fn(),
  BackendBindingsUpdate: vi.fn(),
  DatabaseSchemaList: vi.fn(),
  DatabaseSchemaSave: vi.fn(),
  DebugErrorSave: vi.fn(),
  EndpointMockOutcome: vi.fn(),
  EndpointTest: vi.fn(),
  ValidationRulesDelete: vi.fn(),
  ValidationRulesList: vi.fn(),
  ValidationRulesSave: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedEpList = vi.mocked(ApiEndpointsList)
const mockedEpCreate = vi.mocked(ApiEndpointsCreate)
const mockedEpUpdate = vi.mocked(ApiEndpointsUpdate)
const mockedEpUnlock = vi.mocked(ApiEndpointsUnlock)
const mockedSchemaList = vi.mocked(DatabaseSchemaList)
const mockedSchemaSave = vi.mocked(DatabaseSchemaSave)
const mockedBindingList = vi.mocked(BackendBindingsList)
const mockedBindingGet = vi.mocked(BackendBindingGet)
const mockedBindingCreate = vi.mocked(BackendBindingsCreate)
const mockedBindingUpdate = vi.mocked(BackendBindingsUpdate)
const mockedBindingUnlock = vi.mocked(BackendBindingsUnlock)
const mockedRulesList = vi.mocked(ValidationRulesList)

const NODE = {
  id: 'n1',
  projectId: 'p1',
  pageId: 'pg1',
  nodeKey: 'produk-btn-simpan-01',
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

function makeEndpoint(over: Partial<Record<string, unknown>> = {}): backend.Endpoint {
  return {
    id: 'ep1',
    projectId: 'p1',
    method: 'POST',
    route: '/api/v1/products',
    summary: 'Buat produk',
    description: '',
    authRulesJson: '{}',
    status: 'draft',
    version: 1,
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as backend.Endpoint
}

function makeSchema(over: Partial<Record<string, unknown>> = {}): backend.Schema {
  return {
    id: 'sc1',
    projectId: 'p1',
    tableName: 'products',
    description: '',
    columns: [
      { id: 'c1', schemaId: 'sc1', name: 'id', dataType: 'INTEGER', nullable: false, locked: true, notes: '', position: 0 },
      { id: 'c2', schemaId: 'sc1', name: 'name', dataType: 'TEXT', nullable: false, locked: false, notes: '', position: 1 },
    ],
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as backend.Schema
}

function makeBinding(over: Partial<Record<string, unknown>> = {}): backend.Binding {
  return {
    id: 'b1',
    projectId: 'p1',
    nodeId: 'n1',
    nodeKey: 'produk-btn-simpan-01',
    nodeTag: 'button',
    nodeLabel: 'Simpan',
    pageId: 'pg1',
    pageName: 'Produk',
    endpointId: 'ep1',
    endpointMethod: 'POST',
    endpointRoute: '/api/v1/products',
    endpointStatus: 'draft',
    requestSchemaJson: '{"type":"object"}',
    responseSchemaJson: '{"type":"object"}',
    dbMappingJson: '{"table":"products","columns":[{"name":"id","type":"INTEGER","nullable":false,"locked":true}]}',
    validationJson: '[]',
    errorHandlingJson: '{"errorStatus":422}',
    status: 'draft',
    version: 1,
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as backend.Binding
}

function mountDrawer() {
  return mount(SpecDrawer, {
    props: { projectId: 'p1', node: NODE, pageId: 'pg1', pageName: 'Produk' },
    attachTo: document.body,
  })
}

async function settle() {
  await flushPromises()
  await flushPromises()
  await flushPromises()
}

describe('SpecDrawer', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setI18nLocale('id')
    vi.clearAllMocks()
    mockedEpList.mockReset().mockResolvedValue([])
    mockedEpCreate.mockReset()
    mockedEpUpdate.mockReset()
    mockedEpUnlock.mockReset()
    mockedSchemaList.mockReset().mockResolvedValue([])
    mockedSchemaSave.mockReset()
    mockedBindingList.mockReset().mockResolvedValue([])
    mockedBindingGet.mockReset()
    mockedBindingCreate.mockReset()
    mockedBindingUpdate.mockReset()
    mockedBindingUnlock.mockReset()
    mockedRulesList.mockReset().mockResolvedValue([])
    vi.mocked(ValidationRulesSave).mockReset()
    vi.mocked(ValidationRulesDelete).mockReset()
  })

  it('merender binding node, endpoint, database mapping, schema & validasi rules dengan state draft', async () => {
    const ep = makeEndpoint()
    const sc = makeSchema()
    const binding = makeBinding()
    mockedEpList.mockResolvedValue([ep])
    mockedSchemaList.mockResolvedValue([sc])
    mockedBindingList.mockResolvedValue([binding])
    mockedBindingGet.mockResolvedValue({
      binding,
      validationRules: [],
      responseSchemas: [],
    } as unknown as backend.BindingDetail)

    const wrapper = mountDrawer()
    await settle()

    expect(wrapper.find('[data-spec-node-key]').text()).toBe('produk-btn-simpan-01')
    expect(wrapper.find('[data-binding-id="b1"]').exists()).toBe(true)
    expect(wrapper.find('[data-binding-id="b1"]').attributes('data-binding-status')).toBe('draft')
    expect((wrapper.find('#binding-endpoint').element as HTMLSelectElement).value).toBe('ep1')
    expect((wrapper.find('#endpoint-method').element as HTMLSelectElement).value).toBe('POST')
    expect((wrapper.find('#endpoint-route').element as HTMLInputElement).value).toBe('/api/v1/products')
    expect((wrapper.find('#binding-request-schema').element as HTMLTextAreaElement).value).toBe('{"type":"object"}')
    expect((wrapper.find('#binding-response-schema').element as HTMLTextAreaElement).value).toBe('{"type":"object"}')
    expect((wrapper.find('#binding-error-handling').element as HTMLTextAreaElement).value).toBe('{"errorStatus":422}')
    expect((wrapper.find('#db-table').element as HTMLSelectElement).value).toBe('products')

    const idCol = wrapper.find('[data-db-column="id"]')
    const nameCol = wrapper.find('[data-db-column="name"]')
    expect(idCol.attributes('data-locked')).toBe('1')
    expect(idCol.find('[data-db-locked-mark]').text()).toContain(id.backend.drawer.dbLockedMark)
    expect((idCol.find('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(true)
    expect(nameCol.attributes('data-locked')).toBe('0')
    expect((nameCol.find('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(false)
    expect(mockedRulesList).toHaveBeenCalledWith('p1', 'b1', '')
    expect(wrapper.find('#binding-request-schema').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('[data-action="lock-binding"]').exists()).toBe(true)
    expect(wrapper.find('[data-action="unlock-binding"]').exists()).toBe(false)
  })

  it('menyimpan binding baru dengan database mapping dari kolom terpilih & menampilkan error validasi JSON', async () => {
    const sc = makeSchema()
    mockedSchemaList.mockResolvedValue([sc])
    let savedBinding = makeBinding({ id: 'b2', endpointId: '', endpointMethod: '', endpointRoute: '', version: 1 })
    mockedBindingCreate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Skema JSON tidak valid: $.type: tipe tidak dikenal.', details: { field: 'requestSchemaJson' } }),
    )
    mockedBindingCreate.mockImplementation(async () => savedBinding)
    mockedBindingGet.mockImplementation(async () => ({
      binding: savedBinding,
      validationRules: [],
      responseSchemas: [],
    }) as unknown as backend.BindingDetail)

    const wrapper = mountDrawer()
    await settle()
    expect(wrapper.find('[data-action="save-binding"]').exists()).toBe(true)

    await wrapper.find('#binding-request-schema').setValue('{"type":"bogus"}')
    await wrapper.find('[data-action="save-binding"]').trigger('click')
    await settle()
    expect(wrapper.find('[data-binding-error]').text()).toContain('Skema JSON tidak valid')

    await wrapper.find('#db-table').setValue('products')
    await wrapper.find('[data-db-column="id"] input[type="checkbox"]').setValue(true)
    await wrapper.find('[data-db-column="name"] input[type="checkbox"]').setValue(true)
    await wrapper.find('#binding-request-schema').setValue('{"type":"object","required":["name"]}')
    mockedBindingList.mockResolvedValue([savedBinding])
    await wrapper.find('[data-action="save-binding"]').trigger('click')
    await settle()

    expect(mockedBindingCreate).toHaveBeenLastCalledWith('p1', {
      nodeId: 'n1',
      endpointId: '',
      requestSchemaJson: '{"type":"object","required":["name"]}',
      responseSchemaJson: '{}',
      dbMappingJson: JSON.stringify({
        table: 'products',
        columns: [
          { name: 'id', type: 'INTEGER', nullable: false, locked: true },
          { name: 'name', type: 'TEXT', nullable: false, locked: false },
        ],
      }),
      validationJson: '[]',
      errorHandlingJson: '{}',
      status: 'draft',
    })
    expect(wrapper.find('[data-binding-status-message]').text()).toContain(id.backend.drawer.bindingSaved)
    expect(wrapper.find('[data-binding-id="b2"]').exists()).toBe(true)
    expect(wrapper.find('[data-binding-error]').exists()).toBe(false)
  })

  it('mengunci dan membuka kunci binding lewat dialog konfirmasi; state locked read-only', async () => {
    const ep = makeEndpoint()
    const sc = makeSchema()
    const draftBinding = makeBinding()
    const lockedBinding = makeBinding({ status: 'locked', version: 2 })
    mockedEpList.mockResolvedValue([ep])
    mockedSchemaList.mockResolvedValue([sc])
    let current = draftBinding
    mockedBindingList.mockImplementation(async () => [current])
    mockedBindingGet.mockImplementation(async () => ({
      binding: current,
      validationRules: [],
      responseSchemas: [],
    }) as unknown as backend.BindingDetail)
    mockedBindingUpdate.mockImplementation(async () => lockedBinding)
    mockedBindingUnlock.mockImplementation(async () => {
      current = draftBinding
      return draftBinding
    })

    const wrapper = mountDrawer()
    await settle()

    await wrapper.find('[data-action="lock-binding"]').trigger('click')
    expect(wrapper.find('[data-action="confirm-action"]').exists()).toBe(true)
    expect(wrapper.text()).toContain(id.backend.drawer.confirmLockBody)
    current = lockedBinding
    await wrapper.find('[data-action="confirm-action"]').trigger('click')
    await settle()

    expect(mockedBindingUpdate).toHaveBeenCalledWith(
      'p1',
      'b1',
      expect.objectContaining({ nodeId: 'n1', status: 'locked' }),
    )
    expect(wrapper.find('[data-binding-id="b1"]').attributes('data-binding-status')).toBe('locked')
    expect(wrapper.find('[data-binding-locked-note]').exists()).toBe(true)
    expect(wrapper.find('#binding-request-schema').attributes('disabled')).toBeDefined()
    expect(wrapper.find('#binding-endpoint').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-action="save-binding"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-action="lock-binding"]').exists()).toBe(false)
    expect(wrapper.find('[data-action="unlock-binding"]').exists()).toBe(true)

    await wrapper.find('[data-action="unlock-binding"]').trigger('click')
    await wrapper.find('[data-action="confirm-action"]').trigger('click')
    await settle()
    expect(mockedBindingUnlock).toHaveBeenCalledWith('p1', 'b1')
    expect(wrapper.find('[data-binding-id="b1"]').attributes('data-binding-status')).toBe('draft')
    expect(wrapper.find('#binding-request-schema').attributes('disabled')).toBeUndefined()
  })

  it('membuat endpoint baru, mengunci endpoint, dan menambah skema database', async () => {
    const createdEp = makeEndpoint({ id: 'ep2', method: 'PUT', route: '/api/v1/products/1', routeShort: '' })
    mockedEpCreate.mockResolvedValue(createdEp)
    let epList: backend.Endpoint[] = []
    mockedEpList.mockImplementation(async () => epList)
    const lockedEp = makeEndpoint({ ...createdEp, status: 'locked', version: 2 })
    mockedEpUpdate.mockResolvedValue(lockedEp)
    mockedEpUnlock.mockResolvedValue({ ...lockedEp, status: 'draft' })

    const createdSchema = makeSchema({ id: 'sc2', tableName: 'orders' })
    mockedSchemaSave.mockResolvedValue(createdSchema)
    let schemaList: backend.Schema[] = []
    mockedSchemaList.mockImplementation(async () => schemaList)

    const wrapper = mountDrawer()
    await settle()

    // Buat endpoint.
    await wrapper.find('[data-action="toggle-new-endpoint"]').trigger('click')
    await wrapper.find('#new-endpoint-method').setValue('PUT')
    await wrapper.find('#new-endpoint-route').setValue('/api/v1/products/1')
    epList = [createdEp]
    await wrapper.find('[data-action="create-endpoint"]').trigger('click')
    await settle()
    expect(mockedEpCreate).toHaveBeenCalledWith('p1', {
      method: 'PUT',
      route: '/api/v1/products/1',
      summary: '',
      description: '',
      authRulesJson: '{}',
      status: 'draft',
    })
    expect(wrapper.find('[data-endpoint-editor]').exists()).toBe(true)
    expect((wrapper.find('#endpoint-route').element as HTMLInputElement).value).toBe('/api/v1/products/1')

    // Kunci endpoint lewat konfirmasi.
    await wrapper.find('[data-action="lock-endpoint"]').trigger('click')
    epList = [lockedEp]
    await wrapper.find('[data-action="confirm-action"]').trigger('click')
    await settle()
    expect(mockedEpUpdate).toHaveBeenCalledWith(
      'p1',
      'ep2',
      expect.objectContaining({ method: 'PUT', route: '/api/v1/products/1', status: 'locked' }),
    )
    expect(wrapper.find('#endpoint-route').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-action="unlock-endpoint"]').exists()).toBe(true)

    // Tambah skema database.
    await wrapper.find('[data-action="toggle-schema-form"]').trigger('click')
    await wrapper.find('#new-schema-table').setValue('orders')
    await wrapper.find('#new-schema-columns').setValue('id INTEGER notnull locked\nname TEXT')
    schemaList = [createdSchema]
    await wrapper.find('[data-action="save-schema"]').trigger('click')
    await settle()
    expect(mockedSchemaSave).toHaveBeenCalledWith('p1', {
      id: '',
      tableName: 'orders',
      description: '',
      columns: [
        { name: 'id', dataType: 'INTEGER', nullable: false, locked: true, notes: '' },
        { name: 'name', dataType: 'TEXT', nullable: true, locked: false, notes: '' },
      ],
    })
    expect((wrapper.find('#db-table').element as HTMLSelectElement).value).toBe('orders')
    expect(wrapper.find('[data-db-column="id"]').attributes('data-locked')).toBe('1')
    expect(wrapper.find('[data-db-column="name"]').exists()).toBe(true)
  })
})
