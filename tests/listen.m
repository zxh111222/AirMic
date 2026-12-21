#import "../src/bridge_darwin.h"
#include <math.h>
#include <stdio.h>
#include <unistd.h>
int main(int argc,char**argv){
 if(argc!=2)return 1;
 int code=0;
 AMProbe *p=am_probe_start(argv[1],&code);if(!p)return 2;
 usleep(1050000);
 double amp=am_probe_end(p);
 printf("Virtual input 997 Hz amplitude: %.6f\n",amp);
 return (amp>.012 && amp<.2)?0:3;
}
