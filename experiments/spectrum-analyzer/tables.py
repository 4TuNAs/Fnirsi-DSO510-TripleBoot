from math import *
with open('tables.h','w') as f:
 f.write('#include <stdint.h>\n')
 def tab(t,name,seq):
  f.write('static const '+t+' '+name+'[]={\n')
  for i,v in enumerate(seq): f.write(str(round(v))+(',' if i%16!=15 else ',\n'))
  f.write('};\n')
 tab('int16_t','sine',[32767*sin(2*pi*i/4096) for i in range(4096)])
 tab('int16_t','black',[32767*(.42-.5*cos(2*pi*i/4096)+.08*cos(4*pi*i/4096)) for i in range(4096)])
 tab('uint16_t','logtab',[100*log10(1+i/256) for i in range(256)])
