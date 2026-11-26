import { useCallback, useEffect, useReducer, useRef, useState } from 'react'

const formatter = new Intl.NumberFormat('es-MX', {maximumFractionDigits: 2})
const percent = new Intl.NumberFormat('es-MX', {style: 'percent', maximumFractionDigits: 1})
export const num = value => Number.isFinite(value) ? formatter.format(value) : '—'
export const rate = value => Number.isFinite(value) ? percent.format(value) : '—'
const clock = new Intl.DateTimeFormat('es-MX', {dateStyle:'medium', timeStyle:'medium', timeZone:'America/Merida'})
export const when = value => Number.isFinite(Date.parse(value)) ? clock.format(new Date(value)) : '—'
const day = new Intl.DateTimeFormat('es-MX', {day:'numeric', month:'short', timeZone:'America/Merida'})
export const span = (a,b) => Number.isFinite(Date.parse(a)) && Number.isFinite(Date.parse(b)) ? day.formatRange(new Date(a),new Date(b)) : '—'
export const riskCell = cell => cell?.tasa === null && cell.n < 10 && Number.isFinite(cell.n) ? 'n<10' : rate(cell?.tasa)
export const statusLabels = { activo: '● Activo', en_riesgo: '△ En riesgo', inactivo: '□ Inactivo' }
export const base = '/api/v1'
export async function api(path, options = {}) {
  let result
  const response = await fetch(base + path, {credentials:'same-origin', cache:'no-store', ...options})
  if (response.status === 401 && path !== '/auth/login') window.dispatchEvent(new Event('session-ended'))
  if (response.status !== 204) result = await response.json()
  if (!response.ok) throw Object.assign(new Error('Petición rechazada'),{status:response.status})
  return result
}

export function useResource(path) {
  const [attempt, retry] = useReducer(v => v+1, 0)
  const [state, set] = useState({phase:'loading'})
  useEffect(() => {
    const ctrl = new AbortController()
    set(prev => ({...prev,phase:'loading'}))
    api(path,{signal:ctrl.signal}).then(({data,meta}) => {
      if (!ctrl.signal.aborted) set({data,meta,phase:'ready'})
    }).catch(() => { if (!ctrl.signal.aborted) set(prev => ({...prev,phase:'error'})) })
    return () => ctrl.abort()
  }, [path,attempt])
  return {...state,retry}
}

export const initialStream = {version:null, synced:null, events:[], connections:null, phase:'loading', link:'Conectando'}
export function streamReducer(state, msg) {
  if (msg.type === 'link') return {...state, phase:msg.phase, link:msg.link, connections:null}
  if (msg.tipo === 'conexiones') return {...state,connections:msg.total}
  if (!['snapshot','interaccion.creada','interaccion.actualizada','interaccion.eliminada'].includes(msg.tipo) || !msg.indicadores || !Number.isFinite(msg.version) || (state.version !== null && msg.version < state.version)) return state
  const base={...state,phase:'ready',link:'En línea',version:msg.version,data:msg.indicadores,synced:msg.ts}
  // La foto inicial no es un cambio: solo actualiza la hora de sincronización.
  if (msg.tipo === 'snapshot') return base
  return {...base,events:[{tipo:msg.tipo,ts:msg.ts,...msg.evento},...state.events].slice(0,100)}
}

export function useStream() {
  const [state,dispatch] = useReducer(streamReducer,initialStream)
  const retryRef = useRef(null)
  useEffect(() => {
    let socket, timer, stopped = false, failures = 0
    function connect() {
      clearTimeout(timer)
      if (socket) { socket.onclose = socket.onmessage = socket.onopen = socket.onerror = null; socket.close() }
      dispatch({type:'link',phase:'loading',link:'Conectando'})
      const url = new URL(base+'/ws',location.href)
      url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
      socket = new WebSocket(url)
      socket.onmessage = ({data}) => {
        try { const msg = JSON.parse(data); if (msg?.indicadores) failures = 0; if(msg) dispatch(msg) }
        catch { socket.close() }
      }
      socket.onerror = () => socket.close()
      socket.onclose = ({code}) => {
        if (stopped) return
        if (code === 1008) { stopped = true; window.dispatchEvent(new Event('session-ended')); return }
        dispatch({type:'link',phase:'error',link:'Reconectando'})
        const delay = Math.min(30000,1000 * 2 ** Math.min(failures++,5))
        timer = setTimeout(connect,delay * (.5 + Math.random()*.5))
      }
    }
    retryRef.current = () => { if (!stopped) connect() }
    connect()
    return () => { stopped = true; clearTimeout(timer); socket.onclose = socket.onmessage = socket.onopen = socket.onerror = null; socket.close(); retryRef.current = null }
  },[])
  return {...state,retry:useCallback(() => retryRef.current?.(),[])}
}
