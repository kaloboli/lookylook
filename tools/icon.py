import cairocffi as c, io
from PIL import Image
def draw(n):
    s=c.ImageSurface(c.FORMAT_ARGB32,n,n); x=c.Context(s); k=n/64; x.scale(k,k)
    r=14; x.new_sub_path()
    for cx,cy,a in((50,14,-1.5708),(50,50,0),(14,50,1.5708),(14,14,3.14159)): x.arc(cx,cy,r-2 if False else 12,a,a+1.5708)
    x.close_path(); x.set_source_rgb(.16,.20,.24); x.fill()
    # calm trace, one spike, calm again
    x.set_line_join(c.LINE_JOIN_ROUND); x.set_line_cap(c.LINE_CAP_ROUND); x.set_line_width(5.2)
    x.set_source_rgb(.62,.70,.76); x.move_to(11,40); x.line_to(24,40); x.stroke()
    x.move_to(43,40); x.line_to(53,40); x.stroke()
    x.set_source_rgb(1,.42,.10); x.move_to(24,40); x.line_to(30.5,15); x.line_to(37,50); x.line_to(43,40); x.stroke()
    b=io.BytesIO(); s.write_to_png(b); b.seek(0); return Image.open(b).convert("RGBA")
ims=[draw(n) for n in(16,20,24,32,40,48,64,128,256)]
ims[-1].save("assets/app.ico",sizes=[i.size for i in ims],append_images=ims[:-1])
draw(32).save("assets/tray.png"); draw(256).save("ui/icon.png")
