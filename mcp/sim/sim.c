/* Simulated DSO-510: the real protocol, control and generator code of Open Firmware; only USB, ADC and clock are faked.
   The generator output is wired to the probe through a 5 kHz RC filter (UART: directly). HUM=1: 50 Hz + 47.6 kHz instead. */
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <poll.h>
#include <time.h>
#include <unistd.h>
#include "stream.h"
#include "stream_proto.h"
#include "remote.h"
#include "usbd.h"
static scope_state_t st; static remote_extra_t rx; static uint32_t chg; static bytefifo_t tx; static uint8_t txb[65536];
static double now(void){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return t.tv_sec+t.tv_nsec*1e-9;}
int usbd_cdc_open(void){return 1;} int usbd_configured(void){return 1;} bytefifo_t*usbd_cdc_txfifo(void){return &tx;}
void usbd_cdc_kick(void){uint8_t b[4096];uint32_t n;while((n=bf_read(&tx,b,sizeof b)))for(uint32_t o=0;o<n;){ssize_t k=write(1,b+o,n-o);if(k<=0)exit(0);o+=(uint32_t)k;}}
uint32_t usbd_cdc_read(uint8_t*p,uint32_t m){struct pollfd f={0,POLLIN,0};if(poll(&f,1,0)<=0)return 0;ssize_t n=read(0,p,m);if(n<=0)exit(0);return (uint32_t)n;}
static uint32_t lograte;static double logt0;static uint64_t logn;static double sent_at=-1;static uint16_t bits[UART_BITS_MAX];static uint32_t nbits;
static double volts(double t){
  if(getenv("HUM"))return .06+.52*sin(2*M_PI*50*t)+.015*(sin(2*M_PI*47610*t)>0?1:-1)+.003*(rand()/(double)RAND_MAX-.5);
  gen_cfg_t*g=&st.gen;if(!g->on)return 0;
  double mid=g->offset_dv/10.,a=g->amp_dv/20.;
  if(g->wave==GEN_UART){double k=(t-sent_at)*g->uart.baud;return (sent_at>=0&&k>=0&&k<nbits?bits[(int)k]:uart_idle_code(g))*3.1/4095;}
  if(g->wave==GEN_DC)return g->dc_dv/10.;
  double r=g->freq_hz/5000.,ph=2*M_PI*fmod(t*g->freq_hz,1);
  if(g->wave==GEN_SQUARE)return mid+(fmod(t*g->freq_hz,1)*100<g->duty_pct?a:-a);
  return mid+a/sqrt(1+r*r)*sin(ph-atan(r));
}
static uint8_t adc(double t){double v=volts(t);if(!st.coupling_dc)v-=st.gen.on?st.gen.offset_dv/10.:0;
  double c=128+st.offset+v/(st.probe_x10?10:1)*25000/vdiv_mv[st.vdiv]+(rand()%3-1)*.4;return (uint8_t)(c<0?0:c>255?255:lround(c));}
static int log_start(uint32_t r){lograte=r;logt0=now();logn=0;return 0;} static void log_stop(void){}
static int remote(const char*l){return remote_apply(&st,l,stream_mode()==STREAM_LOG,&chg);}
static const stream_hooks_t hooks={log_start,log_stop,remote};
static void report(void){char t[REMOTE_STATE_MAX];stream_state(t,remote_state(t,sizeof t,&st,&rx));}
int main(void){
  bf_init(&tx,txb,sizeof txb);state_defaults(&st);gen_defaults(&st.gen);rx.batt_pct=77;st.gen.on=getenv("GENON")!=0;stream_init(&hooks);
  scope_state_t old;memset(&old,1,sizeof old);remote_extra_t oldx=rx;double busy=0,next=0;int meta=0;
  for(;;){
    stream_poll();
    if(chg&ACT_SEND){nbits=uart_bits(&st.gen,remote_tx,remote_tx_len,bits);sent_at=now();rx.sending=1;}
    if(chg&ACT_AUTOSET){rx.busy=1;busy=now()+.3;}
    if(rx.busy&&now()>busy){rx.busy=0;st.vdiv=5;st.tdiv=11;control_set_offset(&st,-75);st.trig_level=128;}
    if(chg&(CHG_FE|CHG_TIME))next=now()+.06;
    chg=0;
    if(rx.sending&&now()>sent_at+nbits/(double)st.gen.uart.baud)rx.sending=0;
    if(memcmp(&old,&st,sizeof st)||memcmp(&oldx,&rx,sizeof rx)){old=st;oldx=rx;report();}
    if(stream_mode()==STREAM_LOG){
      if(!logn&&!meta){stream_logmeta(lograte,vdiv_mv[st.vdiv],st.probe_x10,st.coupling_dc,(int16_t)(128+st.offset),2500);meta=1;}
      uint8_t b[1024];while(logt0+(logn+1024)/(double)lograte<now()){for(int i=0;i<1024;i++)b[i]=adc(logt0+(logn+i)/(double)lograte);
        uint32_t o=0;while(o<1024){uint32_t k=stream_log_fit(b+o,1024-o);if(!k)break;o+=k;}
        logn+=1024;}
    }else{meta=0;if(st.run&&!st.menu_open&&!st.gen_open&&!rx.busy&&now()>=next){
      rate_cfg_t r=units_rate_for_tdiv(tdiv_ns[st.tdiv]);double scr=r.rate_hz*(double)tdiv_ns[st.tdiv]*1e-8;int n=4*scr<4800?(int)(4*scr):4800;static uint8_t rec[4800];
      double t=now();for(int i=0;i<n;i++)rec[i]=adc(t+i/(double)r.rate_hz);
      csv_meta_t m={r.rate_hz,vdiv_mv[st.vdiv],st.coupling_dc,st.probe_x10,st.trig_mode,st.edge,(int16_t)(128+st.offset),st.trig_level,(int32_t)(scr/2),1,2500};
      stream_frame(rec,n,&m);next=now()+.025+n/(double)r.rate_hz;}}
    usleep(200);
  }
}
