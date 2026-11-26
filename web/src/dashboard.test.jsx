import React from 'react'
import {afterEach,describe,expect,it,vi} from 'vitest'
import {cleanup,fireEvent,render,screen,waitFor} from '@testing-library/react'
import {Login} from './App'
import {Heat} from './display'
import {initialStream,num,rate,riskCell,streamReducer} from './data'

afterEach(()=>{cleanup();vi.unstubAllGlobals()})
describe('Presentación de indicadores',()=>{
  it('distingue cero de ausencia y expresa tasas como porcentajes',()=>{
    expect(num(null)).toBe('—')
    expect(num(undefined)).toBe('—')
    expect(num(0)).toBe('0')
    expect(rate(null)).toBe('—')
    expect(rate(0)).toBe('0%')
    expect(rate(.125)).toBe('12.5%')
  })
  it('distingue una muestra suprimida, una celda ausente y riesgo cero',()=>{
    expect(riskCell({n:9,tasa:null})).toBe('n<10')
    expect(riskCell()).toBe('—')
    expect(riskCell({n:10,tasa:0})).toBe('0%')
  })
  it('permite recorrer las 168 horas con flechas',()=>{
    render(<Heat cells={[{dia:0,hora:0,total:0},{dia:1,hora:0,total:4}]}/>)
    const first=screen.getByRole('button',{name:/Lunes 00:00 · 0/})
    expect(screen.getAllByRole('button')).toHaveLength(168)
    fireEvent.keyDown(first,{key:'ArrowDown'})
    expect(document.activeElement.getAttribute('aria-label')).toMatch(/Martes 00:00 · 4/)
  })
})
describe('Instantáneas de WebSocket',()=>{
  const msg=(version,total)=>({tipo:'snapshot',version,indicadores:{total}})
  it('ignora versiones antiguas y sustituye los indicadores al borrar',()=>{
    const state=streamReducer(initialStream,msg(8,3))
    expect(streamReducer(state,msg(7,50))).toBe(state)
    expect(streamReducer(state,{...msg(9,1),tipo:'interaccion.eliminada'}).data.total).toBe(1)
  })
  it('conserva cien mensajes y actualiza conexiones sin tocar el total',()=>{
    let state=initialStream
    state=streamReducer(state,{...msg(0,0),ts:'2026-11-26T17:00:00Z'})
    expect(state.events).toHaveLength(0)
    expect(state.synced).toBe('2026-11-26T17:00:00Z')
    for(let i=1;i<104;i++) state=streamReducer(state,{...msg(i,i),tipo:'interaccion.creada',evento:{id_interaccion:'I'+i}})
    expect(state.events).toHaveLength(100)
    expect(state.events.at(-1).id_interaccion).toBe('I4')
    expect(streamReducer(state,{tipo:'conexiones',total:2})).toMatchObject({connections:2,data:{total:103}})
  })
})
it('presenta un error de login genérico y restablece el botón',async()=>{
  let respond
  vi.stubGlobal('fetch',vi.fn(()=>new Promise(resolve=>{respond=resolve})))
  const success=vi.fn()
  render(<Login onSuccess={success}/>)
  expect(screen.getByLabelText('Usuario').autocomplete).toBe('username')
  expect(screen.getByLabelText('Contraseña').autocomplete).toBe('current-password')
  fireEvent.submit(screen.getByRole('button',{name:'Iniciar sesión'}).form)
  expect(screen.getByRole('button',{name:'Iniciando sesión…'}).disabled).toBe(true)
  respond(new Response(JSON.stringify({error:{mensaje:'detalle interno'}}),{status:401}))
  expect((await screen.findByRole('alert')).textContent).toMatch(/No se pudo iniciar sesión/)
  expect(screen.queryByText(/detalle interno/)).toBeNull()
  await waitFor(()=>expect(screen.getByRole('button',{name:'Iniciar sesión'}).disabled).toBe(false))
  expect(success).not.toHaveBeenCalled()
})

it('no duplica la foto inicial al conectar ni al reconectar y termina la sesión con 1008',async()=>{
  const {renderHook,act}=await import('@testing-library/react')
  const {useStream}=await import('./data')
  const sockets=[]
  class Socket {
    constructor(url){this.url=url;this.close=vi.fn();this.send=vi.fn();sockets.push(this)}
  }
  vi.stubGlobal('WebSocket',Socket)
  const ended=vi.fn()
  window.addEventListener('session-ended',ended)
  vi.useFakeTimers()
  try {
    const {result}=renderHook(useStream)
    expect(sockets[0].send).not.toHaveBeenCalled() // el servidor ya envía la foto al conectar
    act(()=>sockets[0].onclose({code:1006}))
    expect(result.current.phase).toBe('error')
    act(()=>vi.advanceTimersByTime(1000))
    expect(sockets).toHaveLength(2)
    expect(sockets[1].send).not.toHaveBeenCalled()
    act(()=>sockets[1].onclose({code:1008}))
    act(()=>vi.advanceTimersByTime(60000))
    expect(ended).toHaveBeenCalledOnce()
    expect(sockets).toHaveLength(2)
  } finally {
    vi.useRealTimers()
    window.removeEventListener('session-ended',ended)
  }
})
