import React, {useEffect,useId,useRef,useState} from 'react'
import Chart from 'chart.js/auto'
import {num,rate} from './data'
import {Icon} from './ui'
import {CardIcon,KpiIcon,Label,drawGlyph,known,nice} from './icons'

export function Table({headers,rows,title}) {
  return <div className="table-scroll" tabIndex={0} aria-label={title}><table aria-label={title}><thead><tr>{headers.map(h=><th key={h} scope="col">{h}</th>)}</tr></thead>
    <tbody>{rows.map((row,i)=><tr key={i}>{row.map((v,j)=><td key={j}>{v ?? '—'}</td>)}</tr>)}</tbody></table></div>
}

export function Card({title,n,resource:r,definition,headers,rows=[],children,wide=false,before,empty}) {
  const [info,setInfo]=useState(false), [tab,setTab]=useState(false)
  const id=useId()
  return <article className={'card'+(wide?' wide':'')} aria-labelledby={id}>
    <header><CardIcon title={title}/><h3 id={id}>{title}</h3>{Number.isFinite(n) && <span className="n">n = {num(n)}</span>}<div className="tools">{children && rows.length>0 && <button className="table-toggle" aria-pressed={tab} onClick={()=>setTab(!tab)}><Icon name={tab?'chart':'table'}/>{tab?'Volver a la vista':'Ver tabla'}</button>}<button className="info" aria-label={'Definición de '+title} aria-expanded={info} aria-controls={id+'-def'} onClick={()=>setInfo(!info)}><Icon name="info"/></button></div></header>
    <p id={id+'-def'} hidden={!info} className="definition">{definition}</p>
    {before}
    {r.phase==='loading' && <p role="status">Cargando datos…</p>}
    {r.phase==='error' && <p role="alert">No se pudo actualizar. <button onClick={r.retry}>Reintentar</button></p>}
    {r.phase==='ready' && !rows.length && (empty ?? <p>Sin registros. <button onClick={r.retry}>Reintentar</button></p>)}
    {rows.length>0 && <div className={r.phase==='ready'?'':'stale'}>{children && !tab ? children : <Table title={title} headers={headers} rows={rows}/>}</div>}
  </article>
}

// Resumen común: datos principales, una barra de distribución y desplegables con el resto.
export function Overview({main,split,groups=[]}) {
  const total=split?.parts.reduce((t,p)=>t+(Number.isFinite(p.value)?p.value:0),0) ?? 0
  return <div className="overview">
    <dl className="stats">{main.map(([name,value,detail])=><div key={name}><dt><KpiIcon name={name}/>{name}</dt><dd>{value}</dd><dd className="detail">{detail}</dd></div>)}</dl>
    {split && total>0 && <figure className="split"><figcaption>{split.title}</figcaption>
      <div className="split-bar" aria-hidden="true">{split.parts.filter(p=>p.value>0).map(p=><i key={p.label} style={{flexGrow:p.value,background:'var(--'+p.color+')'}}/>)}</div>
      <ul>{split.parts.map(p=><li key={p.label}><i aria-hidden="true" style={{background:'var(--'+p.color+')'}}/><span>{p.label}</span><b>{rate(Number.isFinite(p.value)?p.value/total:null)}</b><small>{num(p.value)}</small></li>)}</ul></figure>}
    {groups.length>0 && <div className="accordion">{groups.map(([title,rows])=><details key={title}><summary>{title}<Icon name="chevron"/></summary><dl>{rows.map(([name,value,detail])=><div key={name}><dt>{name}{detail && <small>{detail}</small>}</dt><dd>{value}</dd></div>)}</dl></details>)}</div>}
  </div>
}

const types=['mensaje','comentario','encuesta','reaccion','rsvp_evento','otro']
export function Plot({labels,series,kind='bar',partial=[],title}) {
  const canvas=useRef(null), instance=useRef(null), cursor=useRef(0)
  useEffect(()=>{
    const media=matchMedia('(prefers-color-scheme: dark)')
    let chart
    function draw() {
      chart?.destroy()
      const css=getComputedStyle(document.documentElement)
      const color=key=>css.getPropertyValue('--'+key).trim()
      const ring=kind==='doughnut', line=kind==='line', stacked=series.length>1
      const grid={color:color('line')}, ticks={color:color('muted')}
      const partialColor=color('partial')
      const crosshair={
        id:'dailyCursor',
        afterDatasetsDraw(c) {
          if (!line) return
          const point=c.tooltip?.getActiveElements()[0]?.element
          if (!point) return
          const {ctx,chartArea}=c
          ctx.save();ctx.strokeStyle=color('muted');ctx.lineWidth=1;ctx.beginPath()
          ctx.moveTo(point.x,chartArea.top);ctx.lineTo(point.x,chartArea.bottom);ctx.stroke();ctx.restore()
        }
      }
      const icons=kind==='bar'&&!partial.length&&labels.some(known)
      const glyphs={
        id:'glyphs',
        afterDraw(c) {
          if(!icons) return
          const y=c.scales.y
          labels.forEach((l,i)=>drawGlyph(c.ctx,l,y.right-31,y.getPixelForTick(i)-8,16,color('text')))
        }
      }
      chart=new Chart(canvas.current,{type:kind,plugins:[crosshair,glyphs],data:{labels:labels.map(nice),datasets:series.map((s,i)=>({
        label:s.label,data:s.values,backgroundColor:ring?labels.map(l=>color('c'+(types.indexOf(l)+1))):partial.length?partial.map(p=>p?partialColor:color('c1')):color(s.color || 'c'+(i+1)),
        borderColor:line?color('c1'):color('surface'),borderWidth:ring||line||stacked?2:0,borderSkipped:false,
        maxBarThickness:24,borderRadius:kind==='bar'?4:0,pointRadius:4,pointHitRadius:12,pointBorderColor:color('surface'),
        borderJoinStyle:'round',borderCapStyle:'round'
      }))},options:{responsive:true,maintainAspectRatio:false,animation:false,color:color('text'),locale:'es-MX',
        indexAxis:kind==='bar'&&!partial.length?'y':'x',
        interaction:{mode:line?'index':'nearest',axis:line?'x':'xy',intersect:!line},
        plugins:{legend:{display:stacked,position:'bottom',labels:{boxWidth:10,color:color('text')}}},
        scales:ring?{}:{x:{stacked,beginAtZero:true,grid,ticks},y:{stacked,beginAtZero:true,grid,ticks:icons?{...ticks,color:color('text'),callback:(_,i)=>nice(labels[i])+'\u2003\u2003\u2002'}:ticks}}}})
      instance.current=chart
    }
    draw(); media.addEventListener('change',draw)
    return ()=>{media.removeEventListener('change',draw);chart.destroy()}
  },[labels,series,kind,partial,title])
  function highlight(index) {
    const chart=instance.current
    if (!chart || !labels.length) return
    cursor.current=Math.min(labels.length-1,Math.max(0,index))
    const marks=series.map((_,datasetIndex)=>({datasetIndex,index:cursor.current}))
    const point=chart.getDatasetMeta(0).data[cursor.current]
    if (!point) return
    chart.setActiveElements(marks)
    chart.tooltip.setActiveElements(marks,point.tooltipPosition())
    chart.update('none')
  }
  function clear() {
    const chart=instance.current
    chart?.setActiveElements([])
    chart?.tooltip.setActiveElements([],{x:0,y:0})
    chart?.update('none')
  }
  return <><div className="plot"  style={{height:kind==='bar'&&!partial.length?Math.max(150,labels.length*32+55):230}}><canvas ref={canvas} role="img" tabIndex={0} onFocus={()=>highlight(0)} onBlur={clear} onKeyDown={e=>{
    const delta={ArrowLeft:-1,ArrowUp:-1,ArrowRight:1,ArrowDown:1}[e.key]
    if(delta){e.preventDefault();highlight(cursor.current+delta)}
  }} aria-label={title+' · recorre los valores con las flechas o abre Ver tabla'}/></div>{kind==='doughnut' && <ul className="ring-legend">{labels.map((l,i)=><li key={l}><i style={{background:'var(--c'+(types.indexOf(l)+1)+')'}}/><Label id={l}/><b>{num(series[0].values[i])}</b></li>)}</ul>}</>
}

export const days=['Lunes','Martes','Miércoles','Jueves','Viernes','Sábado','Domingo']
export function Heat({cells}) {
  const [active,setActive]=useState(0)
  const grid=useRef(null)
  const totals=new Map(cells.map(c=>[c.dia*24+c.hora,c.total]))
  const max=Math.max(0,...cells.map(c=>c.total).filter(Number.isFinite))
  const label=i=>days[Math.floor(i/24)]+' '+String(i%24).padStart(2,'0')+':00 · '+num(totals.get(i))+' interacciones'
  function move(e,i) {
    const delta={ArrowRight:1,ArrowLeft:-1,ArrowUp:-24,ArrowDown:24}[e.key]
    if (!delta) return
    e.preventDefault(); grid.current.querySelectorAll('button')[Math.max(0,Math.min(167,i+delta))].focus()
  }
  return <><p className="readout">{label(active)} · UTC−6</p><div className="heat-scroll"><div className="heat" ref={grid}>
    <span/>{Array.from({length:24},(_,h)=><small key={h}>{h}</small>)}
    {days.map((d,day)=><React.Fragment key={d}><strong>{d.slice(0,3)}</strong>{Array.from({length:24},(_,hour)=>{
      const i=day*24+hour,v=totals.get(i)
      return <button key={i} aria-label={label(i)} title={label(i)} tabIndex={active===i?0:-1} onKeyDown={e=>move(e,i)} onFocus={()=>setActive(i)} onMouseEnter={()=>setActive(i)} style={{'--intensity':(v==null?0:10+(max?v/max:0)*90)+'%'}}>{v==null?'—':''}</button>
    })}</React.Fragment>)}</div></div><p className="legend">Interacciones por hora <span className="ramp"/> 0 – {num(max)}</p></>
}
