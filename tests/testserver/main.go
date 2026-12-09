package main
import ("fmt";"os";"os/exec";"os/signal";"golang.zx2c4.com/wireguard/conn";"golang.zx2c4.com/wireguard/device";"golang.zx2c4.com/wireguard/tun")
func main(){
 t,err:=tun.CreateTUN("wgs",1420); if err!=nil{panic(err)}
 d:=device.NewDevice(t,conn.NewDefaultBind(),device.NewLogger(device.LogLevelError,"srv "))
 if err:=d.IpcSet(fmt.Sprintf("private_key=%s\nlisten_port=51820\npublic_key=%s\nallowed_ip=10.66.0.2/32\n",os.Args[1],os.Args[2]));err!=nil{panic(err)}
 d.Up()
 exec.Command("ip","addr","add","10.66.0.1/24","dev","wgs").Run()
 exec.Command("ip","link","set","wgs","up").Run()
 fmt.Println("server up")
 c:=make(chan os.Signal,1);signal.Notify(c,os.Interrupt);<-c}
