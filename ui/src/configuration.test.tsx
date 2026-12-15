// @vitest-environment jsdom
import '@testing-library/jest-dom/vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { dashboardApi } from './api'
import type { ConfigurationDevice, ConfigurationPlan, ConfigurationTemplate, ConfigurationTemplatePlanResponse } from './api'
import { ConfigurationRunPage, ConfigurationTemplatesPage } from './configuration'

const template: ConfigurationTemplate = {
  id: 5, name: 'Access switch baseline', vendor: 'Vendor X', model: 'Model-X',
  os_family: 'Network OS', os_version: '5.4.2', profile: 'vendor-x@5.4.2',
  description: 'Lab-reviewed baseline', commands: ['configure terminal', 'show version'],
  created_by: 'operator', updated_by: 'operator',
  created_at: '2026-12-15T10:00:00Z', updated_at: '2026-12-15T10:00:00Z',
}

const matchingDevice: ConfigurationDevice = {
  id: 7, hostname: 'edge-01', ipAddress: '192.0.2.10', deviceType: 'Model-X',
  osDetection: {
    status: 'unsupported', family: 'Network OS', version: '5.4.2',
    profile: '', profileName: '', confidence: 'medium',
    reason: 'No pre-qualified profile; template plan can still match exact model and version.',
    evidence: [], observedAt: '2026-12-15T10:00:00Z',
  },
}

const runPlan: ConfigurationTemplatePlanResponse = {
  id: 44, hostname: 'edge-01', template: template.name, profile: template.profile,
  commands: template.commands, status: 'draft',
  message: 'Run plan saved. No commands were sent to the device.',
}

const executablePlan: ConfigurationPlan = {
  id: 45, device_id: 7, hostname: 'edge-01', profile: 'cisco-c9200l-iosxe@17.12.4',
  operation: 'template_run', parameters: { vlan_id: 120, vlan_name: 'staff' },
  commands: ['configure terminal', 'vlan 120', 'name staff', 'end'], status: 'draft',
  created_by: 'operator', created_at: '2026-12-15T10:00:00Z',
  execution_started_at: null, execution_completed_at: null, execution_error: '',
}

function mockRunCenter(devices = [matchingDevice]) {
  vi.spyOn(dashboardApi, 'configurationTemplates').mockResolvedValue({ templates: [template] })
  vi.spyOn(dashboardApi, 'configurationDevices').mockResolvedValue({ devices })
  vi.spyOn(dashboardApi, 'configurationPlans').mockResolvedValue({ plans: [] })
  vi.spyOn(dashboardApi, 'createConfigurationTemplatePlan').mockResolvedValue(runPlan)
}

describe('configuration template workflow', () => {
  beforeEach(() => {
    mockRunCenter()
  })

  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  it('lists reusable vendor and firmware-specific templates', async () => {
    render(<ConfigurationTemplatesPage canManage={false}/>)

    expect(await screen.findByRole('heading', { name: 'Access switch baseline' })).toBeInTheDocument()
    expect(screen.getByText('Vendor X · Model-X')).toBeInTheDocument()
    expect(screen.getByText(/configure terminal\s+show version/)).toBeInTheDocument()
  })

  it('creates a vendor-specific command template', async () => {
    vi.spyOn(dashboardApi, 'createConfigurationTemplate').mockResolvedValue({
      template: { ...template, id: 8, name: 'New profile' },
    })
    render(<ConfigurationTemplatesPage canManage/>)

    await screen.findByRole('heading', { name: 'Access switch baseline' })
    fireEvent.change(screen.getByLabelText('Template name'), { target: { value: 'New profile' } })
    fireEvent.change(screen.getByLabelText('Vendor'), { target: { value: 'Vendor X' } })
    fireEvent.change(screen.getByLabelText('Exact model'), { target: { value: 'Model-X' } })
    fireEvent.change(screen.getByLabelText('OS family'), { target: { value: 'Network OS' } })
    fireEvent.change(screen.getByLabelText('OS / firmware version'), { target: { value: '5.4.2' } })
    fireEvent.change(screen.getByLabelText('Profile key'), { target: { value: 'vendor-x@5.4.2' } })
    fireEvent.change(screen.getByLabelText(/Commands · one command per line/), { target: { value: 'show version' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save template' }))

    expect(await screen.findByRole('status')).toHaveTextContent('Template “New profile” created.')
    expect(dashboardApi.createConfigurationTemplate).toHaveBeenCalledWith({
      name: 'New profile', vendor: 'Vendor X', model: 'Model-X', os_family: 'Network OS',
      os_version: '5.4.2', profile: 'vendor-x@5.4.2', description: '', commands: ['show version'],
    })
  })

  it('only enables planning for a matching device and displays the supported execution scope', async () => {
    render(<ConfigurationRunPage canCreatePlan canExecutePlan={false}/>)

    const createButton = await screen.findByRole('button', { name: /Create run plan · not sent/i })
    expect(createButton).toBeEnabled()
    expect(screen.getByText(/Live execution · restricted strategy/)).toBeInTheDocument()

    fireEvent.click(createButton)

    expect(await screen.findByRole('status')).toHaveTextContent('No commands were sent to the device')
    expect(dashboardApi.createConfigurationTemplatePlan).toHaveBeenCalledWith(template.id, matchingDevice.id, {})
  })

  it('collects safe per-run values for template placeholders', async () => {
    const parameterizedTemplate = {
      ...template,
      commands: ['interface {{PORT}}', 'switchport access vlan {{VLAN_ID}}'],
    }
    vi.mocked(dashboardApi.configurationTemplates).mockResolvedValue({ templates: [parameterizedTemplate] })
    vi.mocked(dashboardApi.createConfigurationTemplatePlan).mockResolvedValue({
      ...runPlan,
      commands: ['interface GigabitEthernet1/0/1', 'switchport access vlan 10'],
    })
    render(<ConfigurationRunPage canExecutePlan canCreatePlan/>)

    const createButton = await screen.findByRole('button', { name: /Create run plan · not sent/i })
    expect(createButton).toBeDisabled()
    fireEvent.change(screen.getByLabelText('PORT'), { target: { value: 'GigabitEthernet1/0/1' } })
    fireEvent.change(screen.getByLabelText('VLAN_ID'), { target: { value: '10' } })
    expect(createButton).toBeEnabled()
    fireEvent.click(createButton)

    expect(await screen.findByRole('status')).toHaveTextContent('No commands were sent to the device')
    expect(dashboardApi.createConfigurationTemplatePlan).toHaveBeenCalledWith(
      template.id,
      matchingDevice.id,
      { PORT: 'GigabitEthernet1/0/1', VLAN_ID: '10' },
    )
  })

  it('blocks plan creation when inventory model or firmware does not match', async () => {
    vi.mocked(dashboardApi.configurationDevices).mockResolvedValue({
      devices: [{ ...matchingDevice, deviceType: 'Different-Model' }],
    })
    render(<ConfigurationRunPage canCreatePlan canExecutePlan={false}/>)

    expect(await screen.findByText(/No inventory device currently matches this exact model and firmware/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Create run plan · not sent/i })).toBeDisabled()
    await waitFor(() => expect(dashboardApi.createConfigurationTemplatePlan).not.toHaveBeenCalled())
  })

  it('requires typed target confirmation before executing a qualified VLAN plan', async () => {
    vi.mocked(dashboardApi.configurationPlans).mockResolvedValue({ plans: [executablePlan] })
    vi.spyOn(dashboardApi, 'executeConfigurationPlan').mockResolvedValue({
      id: executablePlan.id, hostname: executablePlan.hostname, status: 'verified',
      message: 'VLAN creation was verified and saved to startup configuration.',
    })
    render(<ConfigurationRunPage canCreatePlan canExecutePlan/>)

    fireEvent.click(await screen.findByRole('button', { name: /Review and apply/ }))
    const applyButton = screen.getByRole('button', { name: /Apply change/ })
    expect(applyButton).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Confirm target hostname'), { target: { value: 'edge-01' } })
    expect(applyButton).toBeEnabled()
    fireEvent.click(applyButton)

    expect(await screen.findByRole('status')).toHaveTextContent('VLAN creation was verified and saved')
    expect(dashboardApi.executeConfigurationPlan).toHaveBeenCalledWith(
      executablePlan.id, executablePlan.hostname, executablePlan.operation,
    )
  })
})
