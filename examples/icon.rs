use image::{Rgba, RgbaImage};

fn main() -> Result<(), image::ImageError> {
    const SIZE: u32 = 1024;
    let mut icon = RgbaImage::new(SIZE, SIZE);
    let key = [
        ([0.50, 0.49], [0.73, 0.72]),
        ([0.65, 0.64], [0.71, 0.58]),
        ([0.72, 0.71], [0.78, 0.65]),
    ];
    for (x, y, pixel) in icon.enumerate_pixels_mut() {
        let x = f64::from(x) / f64::from(SIZE);
        let y = f64::from(y) / f64::from(SIZE);
        if rounded_square(x, y) {
            *pixel = Rgba([24, 24, 27, 255]);
        }
        let radius = (x - 0.40).hypot(y - 0.38);
        let ring = radius > 0.092 && radius < 0.15;
        if ring
            || key
                .iter()
                .any(|&(a, b)| segment_distance([x, y], a, b) < 0.029)
        {
            *pixel = Rgba([250, 250, 250, 255]);
        }
    }
    let path = std::env::args_os()
        .nth(1)
        .unwrap_or_else(|| "assets/icon.png".into());
    icon.save(path)
}

fn rounded_square(x: f64, y: f64) -> bool {
    const EDGES: std::ops::RangeInclusive<f64> = 0.035..=0.965;
    const RADIUS: f64 = 0.22;
    if !EDGES.contains(&x) || !EDGES.contains(&y) {
        return false;
    }
    let center = |position: f64| position.clamp(EDGES.start() + RADIUS, EDGES.end() - RADIUS);
    (x - center(x)).hypot(y - center(y)) <= RADIUS
}

fn segment_distance([x, y]: [f64; 2], [ax, ay]: [f64; 2], [bx, by]: [f64; 2]) -> f64 {
    let (dx, dy) = (bx - ax, by - ay);
    let fraction = (((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy)).clamp(0.0, 1.0);
    (x - (ax + fraction * dx)).hypot(y - (ay + fraction * dy))
}
