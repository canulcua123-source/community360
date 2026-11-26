import React from 'react'
import {Card,Overview,Plot,Heat,days} from './display'
import {EventTag,Icon,Meters} from './ui'
import {Label} from './icons'
import {num,rate,span,statusLabels,when} from './data'

export default function Live({stream:r}) {
  const d=r.data || {}, total=d.total
  const s=d.sentimiento || {}
  const main=[['Interacciones',num(total),span(d.primera,d.ultima)],['Participantes',num(d.participantes),rate(d.cobertura_padron)+' del padrón'],['Por participante',num(d.interacciones_por_participante),'interacciones en promedio'],['Sentimiento medio',num(d.sentimiento_promedio),'escala de −1 a 1']]
  const split={title:'Sentimiento de las interacciones',parts:[{label:'Negativo',value:s.negativo,color:'neg'},{label:'Neutro',value:s.neutro,color:'neu'},{label:'Positivo',value:s.positivo,color:'c1'}]}
  const period=[['Primera interacción',when(d.primera),'UTC−6'],['Última interacción',when(d.ultima),'UTC−6']]
  const scope=[['Cobertura del padrón',rate(d.cobertura_padron),'participantes entre usuarios del padrón'],['Con sentimiento',num(d.n_sentimiento),'interacciones medidas']]
  const kpiRows=[...main.slice(0,1).map(([n,v])=>[n,v,'aceptadas']),...main.slice(1),...split.parts.map(p=>['Sentimiento '+p.label.toLowerCase(),num(p.value),rate(d.n_sentimiento>0?p.value/d.n_sentimiento:null)]),...period,...scope]
  const chart=(key,title,definition,kind='bar')=>{
    const items=d[key] || [], date=key==='serie', topic=key==='por_tema'
    const labels=items.map(v=>date?v.fecha:v.etiqueta), series=[{label:'Interacciones',values:items.map(v=>v.total)}]
    return <Card key={key} {...{title,definition}} resource={r} n={total} headers={[date?'Día':'Categoría','Interacciones',...(topic?['Con sentimiento','Sentimiento medio']:[])]}
      rows={items.map((v,i)=>[date?labels[i]:<Label id={labels[i]}/>,num(v.total),...(topic?[num(v.n_sentimiento),num(v.sentimiento)]:[])])}>
      <Plot {...{title,labels,series,kind}}/>
      {topic && <p className="note">La tabla incluye la media y el tamaño de muestra por tema.</p>}
    </Card>
  }
  const participation=d.por_estatus || [], heat=d.heatmap || [], recent=d.ultimas || []
  return <><div className="section-title"><h2>Tiempo real</h2><span className="live-state"><b className={'link-state '+r.phase}><i aria-hidden="true"/>{r.link}</b> Conexiones {num(r.connections)}</span></div><div className="grid">
    <Card title="Actividad de la comunidad" resource={r} n={total} wide definition="Total de interacciones aceptadas y usuarios distintos que participan. Intensidad = total / participantes. Cobertura = participantes / padrón. La media de sentimiento incluye solo valores informados. Negativo < 0, neutro = 0, positivo > 0. Cada porcentaje divide el conteo entre las interacciones con sentimiento." headers={['Indicador','Valor','Detalle']} rows={r.data?kpiRows:[]}><Overview main={main} split={split} groups={[['Periodo',period],['Cobertura y medición',scope]]}/></Card>
    {chart('por_tipo','Interacciones por tipo','Conteo de interacciones aceptadas por tipo. Cada segmento representa su parte del total.','doughnut')}
    {chart('por_plataforma','Actividad por plataforma','Conteo de interacciones aceptadas por plataforma.')}
    {chart('por_tema','Temas y sentimiento','Conteo de interacciones por tema. Sentimiento = suma de valores informados / número de interacciones del tema con sentimiento.')}
    {chart('etiquetas','Etiquetas','Cada interacción cuenta una vez por etiqueta. La suma puede superar el total de interacciones.')}
    <Card title="Participación por estatus" resource={r} n={d.participantes} definition="Participantes distintos de cada estatus / usuarios del padrón con ese estatus." headers={['Estatus','Participantes','Padrón','Tasa']} rows={participation.map(v=>[statusLabels[v.etiqueta] ?? v.etiqueta,num(v.participantes),num(v.padron),rate(v.tasa)])}><Meters rows={participation.map(v=>({label:statusLabels[v.etiqueta] ?? v.etiqueta,value:rate(v.tasa),ratio:v.tasa,detail:num(v.participantes)+' de '+num(v.padron)+' usuarios del padrón'}))}/></Card>
    {chart('serie','Serie diaria','Conteo por fecha local desde la primera hasta la última interacción, incluidos los días con cero.','line')}
    <Card title="Actividad por día y hora" resource={r} wide n={total} definition="Conteos por día de la semana y hora en UTC−6. Lunes corresponde a 0. Las 168 celdas suman el total." headers={['Día','Hora · UTC−6','Interacciones']} rows={heat.map(v=>[days[v.dia],v.hora,num(v.total)])}><Heat cells={heat}/></Card>
    <Card title="Últimas interacciones" resource={r} n={r.data?recent.length:null} wide definition="Hasta diez interacciones recientes de la instantánea del servidor." headers={['ID','Fecha y hora · UTC−6','Tipo','Plataforma','Tema','Sentimiento']} rows={recent.map(v=>[<code>{v.id_interaccion}</code>,when(v.fecha_hora),<Label id={v.tipo_interaccion}/>,<Label id={v.plataforma}/>,<Label id={v.tema}/>,num(v.sentimiento)])}/>
    <Card title="Consola de eventos" resource={r} n={r.events.length} wide definition="Altas, cambios y bajas de interacciones recibidas por WebSocket, de la más reciente a la más antigua. Guarda hasta cien. Cada evento llega después de que Capella confirmó la escritura, con los indicadores ya recalculados." headers={['Hora · UTC−6','Evento','ID','Tipo','Plataforma','Tema','Sentimiento']} rows={r.events.map(v=>[when(v.ts),<EventTag tipo={v.tipo}/>,<code>{v.id_interaccion}</code>,<Label id={v.tipo_interaccion}/>,<Label id={v.plataforma}/>,<Label id={v.tema}/>,num(v.sentimiento)])}
      before={r.synced && <p className="synced"><Icon name="vivo"/>Conectado · última actualización: {when(r.synced)}</p>}
      empty={<div className="empty"><Icon name="vivo"/><p><b>Sin cambios todavía.</b> Las altas, ediciones y bajas que hagas desde Postman aparecerán aquí al instante.</p></div>}/>
  </div></>
}
