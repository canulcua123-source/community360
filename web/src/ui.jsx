import React from 'react'
const paths={
  chevron:'M6 9l6 6 6-6',
  user:'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM4 20c1.2-3.6 4.2-5 8-5s6.8 1.4 8 5',
  lock:'M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 0 1 7 0v3',
  eye:'M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12ZM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z',
  eyeOff:'M3 3l18 18M10 6a9 9 0 0 1 2-.3c6 0 9.500 6.300 9.500 6.300a16 16 0 0 1-3 3.700M6.500 7.500A16 16 0 0 0 2.500 12s3.500 6.300 9.500 6.300c1.500 0 2.900-.4 4.100-1M9.900 9.900a3 3 0 0 0 4.200 4.200',
  alert:'M12 4 2.800 20h18.400ZM12 10v4.500M12 17.300v.2',
  caps:'M12 4 4.500 12H9v4h6v-4h4.500ZM9 20h6',
  shield:'M12 3 5 6v5c0 4.600 2.900 8 7 10 4.100-2 7-5.400 7-10V6ZM9 12l2.200 2.200L15.500 10',
  sintesis:'M5 4h14v16H5zM8.500 8.500h7M8.500 12h7M8.500 15.500h4',
  vivo:'M3 12h4l2.500-7 5 14 2.500-7h4',
  historico:'M4 20V4M4 20h16M8.500 16v-5M13 16V8M17.500 16v-3',
  table:'M4 5h16v14H4zM4 10h16M4 14.500h16M10 5v14',
  chart:'M4 20h16M7 16v-5M12 16V6M17 16v-8',
  info:'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18ZM12 11v5.500M12 7.700v.2',
  exit:'M10 4H5v16h5M15 8l4 4-4 4M19 12H9'
}
export const Icon=({name})=><svg className="icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d={paths[name]}/></svg>
export const Brand=()=><div className="brand"><svg className="mark" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="12.500"/><circle className="dot" cx="16" cy="16" r="4.500"/><circle className="dot" cx="24.800" cy="7.200" r="3"/></svg><span>Community <b>360</b></span></div>
const kinds={'interaccion.creada':['ok','+','creada'],'interaccion.actualizada':['mod','~','actualizada'],'interaccion.eliminada':['del','−','eliminada'],snapshot:['snap','○','snapshot']}
export function EventTag({tipo}){const [k,s,t]=kinds[tipo] ?? ['snap','·',tipo];return <span className={'tag '+k}><b aria-hidden="true">{s}</b>{t}</span>}
export function Meters({rows}){return <ul className="meters">{rows.map(r=><li key={r.label}><div><span>{r.label}</span><strong>{r.value}</strong></div><div className="bar"><i style={{width:(Number.isFinite(r.ratio)?Math.min(100,Math.max(0,r.ratio*100)):0)+'%'}}/></div><small>{r.detail}</small></li>)}</ul>}
