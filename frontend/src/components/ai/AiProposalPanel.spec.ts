import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  AiFeaturesStatus,
  AiProposalApprove,
  AiProposalPreviewHtml,
  AiProposalReject,
  AiProposalsList,
} from '../../../wailsjs/go/main/App'
import type { features } from '../../../wailsjs/go/models'
import AiProposalPanel from './AiProposalPanel.vue'
import AiGenerationNotice from './AiGenerationNotice.vue'
import AiUnavailableNotice from './AiUnavailableNotice.vue'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'
import { useAiFeaturesStore } from '../../stores/aiFeatures'

vi.mock('../../../wailsjs/go/main/App', () => ({
  AiFeaturesStatus: vi.fn(),
  AiProposalApprove: vi.fn(),
  AiProposalPreviewHtml: vi.fn(),
  AiProposalReject: vi.fn(),
  AiProposalsList: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedStatus = vi.mocked(AiFeaturesStatus)
const mockedApprove = vi.mocked(AiProposalApprove)
const mockedReject = vi.mocked(AiProposalReject)
const mockedPreview = vi.mocked(AiProposalPreviewHtml)
const mockedList = vi.mocked(AiProposalsList)

function proposal(over: Partial<Record<string, unknown>> = {}): features.Proposal {
  return {
    id: 'pr1',
    projectId: 'p1',
    taskId: 'task-abcdef12',
    type: 'design_tokens_patch',
    schemaName: 'design_tokens_patch',
    sourceRef: 'design-system',
    title: 'Perubahan Design System',
    payload: { patches: [{ action: 'update', token_key: 'color-primary', value: '#111827' }] },
    raw: '',
    status: 'pending',
    createdAt: '2026-12-25T10:00:00Z',
    decidedAt: '',
    decidedNote: '',
    appliedSummary: '',
    ...over,
  } as unknown as features.Proposal
}

function mountPanel(proposals: features.Proposal[], over: Record<string, unknown> = {}) {
  return mount(AiProposalPanel, {
    props: { projectId: 'p1', proposals, loading: false, error: null, ...over },
  })
}

function designProposal(): features.Proposal {
  return proposal({
    preview: {
      tokens: [
        {
          action: 'update',
          tokenKey: 'color-primary',
          before: { category: 'color', value: '#3B82F6', notes: '' },
          after: { category: 'color', value: '#111827', notes: '' },
          valid: true,
        },
      ],
      components: [
        {
          componentKey: 'ds-button-primary-001',
          before: {},
          after: {},
          versionAfter: 2,
          changed: ['css'],
          valid: true,
        },
      ],
    },
  })
}

describe('AiProposalPanel', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setI18nLocale('id')
    const store = useAiFeaturesStore()
    store.projectId = 'p1'
    mockedStatus.mockReset().mockResolvedValue({
      projectId: 'p1',
      configured: true,
      reason: '',
      providerCount: 1,
      modelCount: 1,
      designVersion: 1,
    } as unknown as features.Status)
    mockedList.mockReset().mockResolvedValue([])
    mockedApprove.mockReset().mockResolvedValue(proposal({ status: 'approved' }))
    mockedReject.mockReset().mockResolvedValue(proposal({ status: 'rejected' }))
    mockedPreview.mockReset().mockResolvedValue('<!doctype html><html><body><main>preview</main></body></html>')
  })

  afterEach(() => setI18nLocale('id'))

  it('menampilkan diff sebelum/sesudah patch token & komponen', () => {
    const wrapper = mountPanel([designProposal()])
    const card = wrapper.find('[data-ai-proposal-id="pr1"]')
    expect(card.exists()).toBe(true)
    expect(card.text()).toContain(id.ai.proposal.type.design_tokens_patch)
    expect(card.find('[data-token-diff="color-primary"] [data-diff-before]').text()).toContain('#3B82F6')
    expect(card.find('[data-token-diff="color-primary"] [data-diff-after]').text()).toContain('#111827')
    expect(card.find('[data-component-diff="ds-button-primary-001"]').text()).toContain('v2')
    expect(card.find('[data-component-diff="ds-button-primary-001"]').text()).toContain('css')
  })

  it('setujui dengan konfirmasi & catatan memanggil AiProposalApprove lalu emit decided', async () => {
    const wrapper = mountPanel([designProposal()])
    await wrapper.find('[data-action="ai-proposal-approve"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.text()).toContain(id.ai.proposal.approveTitle)
    await dialog.find('#ai-proposal-note').setValue('tampilan lebih kontras')
    await dialog.find('[data-action="ai-proposal-approve-confirm"]').trigger('click')
    await flushPromises()

    expect(mockedApprove).toHaveBeenCalledWith('p1', 'pr1', null, 'tampilan lebih kontras')
    expect(wrapper.emitted('decided')).toHaveLength(1)
    expect(wrapper.emitted('decided')![0][1]).toBe('approved')
  })

  it('edit payload valid mengganti payload yang dikirim saat approve; JSON invalid ditolak', async () => {
    const wrapper = mountPanel([proposal()])
    await wrapper.find('[data-action="ai-proposal-edit"]').trigger('click')

    // JSON rusak → error, tidak keluar dari mode edit.
    await wrapper.find('[data-ai-proposal-edit]').setValue('{bukan json')
    await wrapper.find('[data-action="ai-edit-save"]').trigger('click')
    expect(wrapper.find('[data-ai-edit-error]').text()).toContain(id.ai.proposal.editInvalid)
    expect(mockedApprove).not.toHaveBeenCalled()

    // Array juga bukan objek payload yang sah.
    await wrapper.find('[data-ai-proposal-edit]').setValue('[1,2]')
    await wrapper.find('[data-action="ai-edit-save"]').trigger('click')
    expect(wrapper.find('[data-ai-edit-error]').text()).toContain(id.ai.proposal.editInvalid)

    const edited = { patches: [{ action: 'update', token_key: 'color-primary', value: '#000000' }] }
    await wrapper.find('[data-ai-proposal-edit]').setValue(JSON.stringify(edited))
    await wrapper.find('[data-action="ai-edit-save"]').trigger('click')
    expect(wrapper.find('[data-proposal-edited-badge]').exists()).toBe(true)

    await wrapper.find('[data-action="ai-proposal-approve"]').trigger('click')
    await wrapper.find('[data-action="ai-proposal-approve-confirm"]').trigger('click')
    await flushPromises()
    expect(mockedApprove).toHaveBeenCalledWith('p1', 'pr1', edited, '')
  })

  it('tolak dengan konfirmasi memanggil AiProposalReject', async () => {
    const wrapper = mountPanel([proposal()])
    await wrapper.find('[data-action="ai-proposal-reject"]').trigger('click')
    expect(wrapper.find('[role="dialog"]').text()).toContain(id.ai.proposal.rejectTitle)
    await wrapper.find('[data-action="ai-proposal-reject-confirm"]').trigger('click')
    await flushPromises()
    expect(mockedReject).toHaveBeenCalledWith('p1', 'pr1', '')
    expect(wrapper.emitted('decided')![0][1]).toBe('rejected')
  })

  it('gagal approve menampilkan error usulan & dialog tetap terbuka tanpa emit decided', async () => {
    mockedApprove.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Usulan AI tidak valid: node hilang' }),
    )
    const wrapper = mountPanel([proposal({ type: 'ui_page_generation', payload: { html: '<main></main>' } })])
    await wrapper.find('[data-action="ai-proposal-approve"]').trigger('click')
    await wrapper.find('[data-action="ai-proposal-approve-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-ai-confirm-error]').text()).toContain('node hilang')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    expect(wrapper.emitted('decided')).toBeUndefined()
  })

  it('pratinjau halaman UI memuat HTML sandbox dan menampilkan peringatan ID hilang', async () => {
    const pageProposal = proposal({
      type: 'ui_page_generation',
      payload: { page_id: 'pg1', html: '<main data-myflow-id="a-01"></main>', notes: 'tambah kotak' },
      preview: {
        pageId: 'pg1',
        isNewPage: false,
        pageName: 'Produk',
        route: '/produk',
        html: '<main></main>',
        removedNodeKeys: [],
        notes: 'tambah kotak',
        currentVersion: 2,
        lostNodeKeys: ['tombol-lama-01'],
      },
    })
    const wrapper = mountPanel([pageProposal])
    const card = wrapper.find('[data-ai-proposal-id="pr1"]')
    expect(card.find('[data-proposal-lost-keys]').text()).toContain('tombol-lama-01')
    await card.find('[data-action="ai-proposal-preview"]').trigger('click')
    await flushPromises()
    expect(mockedPreview).toHaveBeenCalledWith('p1', 'pr1')
    const frame = wrapper.find('[data-proposal-preview] iframe[data-sandbox-frame]')
    expect(frame.exists()).toBe(true)
    expect(frame.attributes('sandbox')).toBe('allow-scripts')
    expect(frame.attributes('srcdoc')).toContain('<main>preview</main>')
  })

  it('menampilkan isi usulan error_fix (analisis, perubahan, verifikasi, catatan tidak diterapkan otomatis)', () => {
    const fix = proposal({
      id: 'pr-fix',
      type: 'error_fix',
      title: 'Perbaikan error',
      sourceRef: 'dbg1',
      payload: {
        analysis: 'Handler salah',
        root_cause: 'Fungsi tidak ada',
        proposed_changes: [{ file: 'src/a.js', description: 'Perbaiki nama', diff: '- x\n+ y' }],
        verification_steps: ['Jalankan ulang halaman'],
      },
    })
    const wrapper = mountPanel([fix])
    const text = wrapper.find('[data-ai-proposal-id="pr-fix"]').text()
    expect(text).toContain('Handler salah')
    expect(text).toContain('Fungsi tidak ada')
    expect(text).toContain('src/a.js')
    expect(text).toContain('Jalankan ulang halaman')
    expect(wrapper.find('[data-proposal-fix-note]').text()).toContain('Native Agent')
  })

  it('menampilkan usulan idea_insight termasuk dokumen markdown tersanitasi', () => {
    const insight = proposal({
      id: 'pr-ins',
      type: 'idea_insight',
      title: 'Analisis Ide',
      payload: {
        missing: [{ area: 'Reset password', description: 'Belum ada' }],
        risks: [{ title: 'Brute force', description: 'Belum dibatasi' }],
        document: '# Dokumen\n\n**Tebal** <script>alert(1)</script>',
      },
    })
    const wrapper = mountPanel([insight])
    const card = wrapper.find('[data-ai-proposal-id="pr-ins"]')
    expect(card.text()).toContain('Reset password')
    expect(card.text()).toContain('Brute force')
    const doc = card.find('[data-proposal-document]')
    expect(doc.html()).toContain('<strong>Tebal</strong>')
    expect(doc.html()).not.toContain('<script')
  })
})

describe('AiUnavailableNotice & AiGenerationNotice', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedStatus.mockReset()
    mockedList.mockReset()
    mockedApprove.mockReset()
    mockedReject.mockReset()
    mockedPreview.mockReset()
  })

  it('menampilkan alasan belum terkonfigurasi dan tautan Settings', () => {
    const wrapper = mount(AiUnavailableNotice, {
      props: {
        status: { configured: false, reason: 'no_default_model', providerCount: 1, modelCount: 1 } as unknown as features.Status,
      },
    })
    expect(wrapper.find('[data-ai-unavailable]').text()).toContain(id.ai.unavailable.noDefaultModel)
    const link = wrapper.find('[data-ai-settings-link]')
    expect(link.exists()).toBe(true)
    expect(link.attributes('href') ?? link.attributes('to')).toBe('/settings?tab=ai')
    expect(wrapper.find('[data-ai-unavailable]').text()).toContain(id.ai.unavailable.hint)
  })

  it('tidak merender apa pun bila status belum dimuat', () => {
    const wrapper = mount(AiUnavailableNotice, { props: { status: null } })
    expect(wrapper.find('[data-ai-unavailable]').exists()).toBe(false)
  })

  it('menampilkan loading, error, dan output invalid (raw + errors) apa adanya', async () => {
    const loading = mount(AiGenerationNotice, {
      props: { loading: true, error: null, result: null },
    })
    expect(loading.find('[data-ai-loading]').exists()).toBe(true)

    const failed = mount(AiGenerationNotice, {
      props: { loading: false, error: 'provider 500', result: null },
    })
    expect(failed.find('[data-ai-error]').text()).toContain('provider 500')

    const invalid = mount(AiGenerationNotice, {
      props: {
        loading: false,
        error: null,
        result: {
          taskId: 't1',
          valid: false,
          raw: '{"title":""}',
          errors: ['$.title: harus diisi'],
          attempts: 3,
          proposals: [],
        } as unknown as features.GenerationResult,
      },
    })
    expect(invalid.find('[data-ai-invalid-result]').text()).toContain(id.ai.generation.invalidTitle)
    expect(invalid.find('[data-ai-invalid-result]').text()).toContain('3')
    expect(invalid.find('[data-ai-invalid-raw]').text()).toContain('{"title":""}')
    expect(invalid.find('[data-ai-invalid-result]').text()).toContain('$.title: harus diisi')
  })
})
