// @vitest-environment jsdom
import '@testing-library/jest-dom/vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { dashboardApi, type DashboardData } from './api'
import { Overview, TopologyMap } from './components/dashboard'

const data:DashboardData = {
  generatedAt:'2026-01-01T00:00:00Z',
  overview:{monitored:2,online:1,offline:1,openAlerts:1},
  devices:[],events:[],latency:[],cpu:[],memory:[],topology:[],
}

describe('dashboard widget layout',()=>{
  afterEach(()=>{
    cleanup()
    vi.restoreAllMocks()
  })

  it('uses the saved order and ignores duplicate or unknown widget IDs',async()=>{
    vi.spyOn(dashboardApi,'dashboardLayout').mockResolvedValue({
      name:'default',widgets:['devices','unknown','latency','devices'],
    })
    render(<Overview data={data} canCustomize/>)

    await waitFor(()=>expect(screen.getByRole('button',{name:'Customize dashboard'})).toBeEnabled())
    const widgetIds=[...document.querySelectorAll<HTMLElement>('[data-dashboard-widget]')]
      .map(widget=>widget.dataset.dashboardWidget)
    expect(widgetIds).toEqual(['devices','latency'])
  })

  it('saves a widget reorder for the current operator',async()=>{
    vi.spyOn(dashboardApi,'dashboardLayout').mockResolvedValue({
      name:'default',widgets:['summary','latency','posture','resources','devices'],
    })
    const saveLayout=vi.spyOn(dashboardApi,'saveDashboardLayout').mockResolvedValue({status:'saved'})
    render(<Overview data={data} canCustomize/>)

    const customize=await screen.findByRole('button',{name:'Customize dashboard'})
    await waitFor(()=>expect(customize).toBeEnabled())
    fireEvent.click(customize)
    fireEvent.click(screen.getByRole('button',{name:'Move Fleet posture up'}))
    fireEvent.click(screen.getByRole('checkbox',{name:'Network latency'}))
    fireEvent.click(screen.getByRole('button',{name:'Save layout'}))

    await waitFor(()=>expect(saveLayout).toHaveBeenCalledWith([
      'summary','posture','resources','devices',
    ]))
    expect(await screen.findByRole('status')).toHaveTextContent('Dashboard layout saved.')
  })

  it('zooms the topology canvas in and reports the new scale accessibly',()=>{
    const topologyData:DashboardData = {
      ...data,
      devices:[{
        id:1,hostname:'router-1',ipAddress:'192.0.2.1',type:'Router',
        location:'Lab',status:'online',rttMs:1,lastUpdate:null,
      }],
    }
    render(<TopologyMap data={topologyData}/>)

    expect(screen.getByRole('img',{name:/at 100 percent zoom/})).toHaveAttribute('width','900')
    fireEvent.click(screen.getByRole('button',{name:'Zoom in topology'}))
    expect(screen.getByRole('img',{name:/at 110 percent zoom/})).toHaveAttribute('width','990')
  })
})
