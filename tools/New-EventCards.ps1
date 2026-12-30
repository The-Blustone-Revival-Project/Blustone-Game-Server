# SPDX-License-Identifier: GPL-3.0-only
# Render the local, noncommercial event notices with standard Windows fonts.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$output = Join-Path $PSScriptRoot '../.local/reference'
function New-FixtureEventCard([string] $Id, [string] $Kicker, [string] $Title, [string] $Line, [string] $Base, [string] $Tint, [string] $Figure) {
    # Spring's sprite is 602 x 665. Village notices have a separate landscape layout.
    $recruit = $Id.StartsWith('recruit-')
    $width, $height = if ($recruit) { 602, 665 } else { 640, 280 }
    $bitmap = [Drawing.Bitmap]::new($width, $height)
    $g = [Drawing.Graphics]::FromImage($bitmap)
    $g.SmoothingMode = 'AntiAlias'
    $g.TextRenderingHint = 'AntiAliasGridFit'
    $background = [Drawing.Drawing2D.LinearGradientBrush]::new(
        [Drawing.Rectangle]::new(0,0,$width,$height), [Drawing.ColorTranslator]::FromHtml($Base),
        [Drawing.ColorTranslator]::FromHtml($Tint), 15.0)
    $g.FillRectangle($background, 0,0,$width,$height)
    $glow = [Drawing.SolidBrush]::new([Drawing.Color]::FromArgb(27,255,255,255))
    $gold = [Drawing.SolidBrush]::new([Drawing.ColorTranslator]::FromHtml('#ffdf94'))
    $heading = [Drawing.Font]::new('Segoe UI', 34, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
    $caption = [Drawing.Font]::new('Segoe UI', 22, [Drawing.FontStyle]::Regular, [Drawing.GraphicsUnit]::Pixel)
    $tag = [Drawing.Font]::new('Segoe UI', 18, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
    try {
        if ($recruit) {
            $titleFont = [Drawing.Font]::new('Segoe UI', 53, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
            $numberFont = [Drawing.Font]::new('Segoe UI', 68, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
            $format = [Drawing.StringFormat]::new()
            $format.Alignment = [Drawing.StringAlignment]::Center
            $ring = [Drawing.Pen]::new([Drawing.Color]::FromArgb(125,255,223,148), 2)
            try {
                # Keep the lower 150 pixels clear for the client's draw controls.
                $glow.Color = [Drawing.Color]::FromArgb(28,12,7,29)
                foreach ($r in @(390,315,242,165,126,106)) {
                    $g.FillEllipse($glow,301-$r,270-$r,2*$r,2*$r)
                }
                $g.DrawEllipse($ring,195,164,212,212)
                foreach ($x in @(105,497)) {
                    $g.FillPolygon($gold,[Drawing.Point[]]@(
                        [Drawing.Point]::new($x,248), [Drawing.Point]::new(($x+5),265),
                        [Drawing.Point]::new(($x+19),270), [Drawing.Point]::new(($x+5),275),
                        [Drawing.Point]::new($x,292), [Drawing.Point]::new(($x-5),275),
                        [Drawing.Point]::new(($x-19),270), [Drawing.Point]::new(($x-5),265)
                    ))
                }
                $g.DrawString($Kicker,$tag,$gold,301,39,$format)
                $g.DrawString($Title,$titleFont,[Drawing.Brushes]::White,301,64,$format)
                $g.DrawString($Figure,$numberFont,[Drawing.Brushes]::White,301,215,$format)
                $g.DrawString('300 MANDA',$tag,$gold,301,301,$format)
                $g.DrawString('One free draw daily',$heading,[Drawing.Brushes]::White,301,400,$format)
                $g.DrawString($Line,$caption,[Drawing.Brushes]::White,301,452,$format)
            } finally {
                foreach ($obj in @($titleFont,$numberFont,$format,$ring)) { $obj.Dispose() }
            }
        } else {
            foreach ($r in @(175,135,98,69)) { $g.FillEllipse($glow,527-$r,140-$r,2*$r,2*$r) }
            $g.FillRectangle($gold, 32,45,51,5)
            $g.DrawString($Kicker,$tag,$gold,28,63)
            $g.DrawString($Title,$heading,[Drawing.Brushes]::White,26,89)
            $g.DrawString($Line,$caption,[Drawing.Brushes]::White,28,165)
            $size = $g.MeasureString($Figure,$heading)
            $g.DrawString($Figure,$heading,[Drawing.Brushes]::White,[single](527-$size.Width/2),[single](150-$size.Height/2))
        }
        $bitmap.Save((Join-Path $output "$Id.png"),[Drawing.Imaging.ImageFormat]::Png)
    } finally {
        foreach ($obj in @($heading,$caption,$tag,$background,$glow,$gold,$g,$bitmap)) {$obj.Dispose()}
    }
}
New-FixtureEventCard 'supply' 'DAILY SIGN-IN' 'Captain supplies' 'Collect today''s sign-in bonus.' '#123357' '#098a98' 'DAY'
New-FixtureEventCard 'blitz' 'GUILD BAR' 'Blitz registration' 'Confirm your team in the Guild Bar.' '#251b56' '#9c405f' '10+'
New-FixtureEventCard 'stars' 'AIRPORT' 'Midgard Snowfields' 'Earn stars to unlock three chests.' '#133451' '#496bbc' '30★'
New-FixtureEventCard 'outfits' 'BOUTIQUE' 'Tyltyl collection' 'Try on three outfits in the Dress Shop.' '#782342' '#d6633b' '3'
New-FixtureEventCard 'recruit-christmas' 'RECRUIT' 'Christmas' 'Single draw for 30 Manda' '#104039' '#ad2548' '10+1'
New-FixtureEventCard 'recruit-valentine' 'RECRUIT' 'Valentine''s Day' 'Single draw for 30 Manda' '#6a1841' '#e24568' '10+1'
New-FixtureEventCard 'recruit-summer' 'RECRUIT' 'Summer' 'Single draw for 30 Manda' '#125185' '#00a3bf' '10+1'
New-FixtureEventCard 'recruit-halloween' 'RECRUIT' 'Halloween' 'Single draw for 30 Manda' '#321945' '#bf5521' '10+1'
New-FixtureEventCard 'recruit-new-year' 'RECRUIT' 'New Year' 'Single draw for 30 Manda' '#701433' '#c99730' '10+1'
