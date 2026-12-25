// 探路用：一个只有菜单栏图标的空程序，要占多少内存
#import <Cocoa/Cocoa.h>
#include <mach/mach.h>
static double mb(void) { task_vm_info_data_t i; mach_msg_type_number_t n = TASK_VM_INFO_COUNT; task_info(mach_task_self(), TASK_VM_INFO, (task_info_t)&i, &n); return i.phys_footprint / 1e6; }
int main(int c, char **v) {
	@autoreleasepool {
		printf("%s 刚起来 %.1f MB\n", v[0], mb());
		if (c > 1) {
			NSStatusItem *b;
			[NSApplication sharedApplication];
			printf("%s 有了 NSApp %.1f MB\n", v[0], mb());
			[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
			b = [NSStatusBar.systemStatusBar statusItemWithLength:NSSquareStatusItemLength];
			b.button.image = [NSImage imageWithSystemSymbolName:@"internaldrive" accessibilityDescription:@"x"];
			dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 6e9), dispatch_get_main_queue(), ^{ printf("%s 有了图标 %.1f MB\n", v[0], mb()); (void)b; exit(0); });
			[NSApp run];
		}
	}
}
